package portalserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	ntfyQueueSize     = 64
	ntfyMaxAttempts   = 3
	ntfyHTTPTimeout   = 5 * time.Second
	ntfyRetryDelay    = 250 * time.Millisecond
	ntfyShutdownDrain = 500 * time.Millisecond
	ntfyResponseRead  = 4 << 10
)

type ntfyEvent struct {
	threadID   int64
	courseName string
}

type ntfyPublisher struct {
	publishURL string
	token      string
	publicURL  string
	client     *http.Client
	jobs       chan ntfyEvent
	ctx        context.Context
	cancel     context.CancelFunc
	retryDelay time.Duration
	wg         sync.WaitGroup
	closeOnce  sync.Once
	mu         sync.RWMutex
	closed     bool
}

func newNTFYPublisher(publishURL, token, publicURL string) (*ntfyPublisher, error) {
	publishURL = strings.TrimSpace(publishURL)
	if publishURL == "" {
		return nil, nil
	}
	if err := validateNTFYURL(publishURL, "ntfy publish URL"); err != nil {
		return nil, err
	}
	publicURL = strings.TrimSpace(publicURL)
	if publicURL != "" {
		parsed, err := url.Parse(publicURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
			return nil, fmt.Errorf("PORTAL_PUBLIC_URL must be an HTTP(S) origin without credentials, path, query, or fragment")
		}
		publicURL = strings.TrimRight(publicURL, "/")
	}
	ctx, cancel := context.WithCancel(context.Background())
	publisher := &ntfyPublisher{
		publishURL: publishURL,
		token:      strings.TrimSpace(token),
		publicURL:  publicURL,
		client:     &http.Client{Timeout: ntfyHTTPTimeout},
		jobs:       make(chan ntfyEvent, ntfyQueueSize),
		ctx:        ctx,
		cancel:     cancel,
		retryDelay: ntfyRetryDelay,
	}
	publisher.wg.Add(1)
	go publisher.run()
	return publisher, nil
}

func validateNTFYURL(raw, label string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Fragment != "" {
		return fmt.Errorf("%s must be an absolute HTTP(S) URL without a fragment", label)
	}
	return nil
}

func (p *ntfyPublisher) enqueue(event ntfyEvent) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return false
	}
	select {
	case p.jobs <- event:
		return true
	default:
		return false
	}
}

func (p *ntfyPublisher) run() {
	defer p.wg.Done()
	for {
		select {
		case <-p.ctx.Done():
			return
		case event, ok := <-p.jobs:
			if !ok {
				return
			}
			if err := p.publish(p.ctx, event); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("ntfy delivery for thread %d failed: %v", event.threadID, err)
			}
		}
	}
}

func (p *ntfyPublisher) close() {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		close(p.jobs)
		p.mu.Unlock()
		timer := time.AfterFunc(ntfyShutdownDrain, p.cancel)
		p.wg.Wait()
		timer.Stop()
		p.cancel()
		if dropped := len(p.jobs); dropped > 0 {
			log.Printf("ntfy shutdown discarded %d queued notifications", dropped)
		}
	})
	p.wg.Wait()
}

func (p *ntfyPublisher) publish(ctx context.Context, event ntfyEvent) error {
	var lastErr error
	for attempt := 1; attempt <= ntfyMaxAttempts; attempt++ {
		retryable, err := p.post(ctx, event)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retryable || attempt == ntfyMaxAttempts {
			break
		}
		delay := p.retryDelay * time.Duration(1<<(attempt-1))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

func (p *ntfyPublisher) post(ctx context.Context, event ntfyEvent) (bool, error) {
	message := "New question"
	if course := strings.TrimSpace(event.courseName); course != "" {
		message += " in " + course
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.publishURL, bytes.NewBufferString(message))
	if err != nil {
		return false, errors.New("could not construct ntfy request")
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("Title", "New question")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	if p.publicURL != "" {
		req.Header.Set("Click", p.publicURL+adminDiscussionDeepLink(event.threadID))
	}
	resp, err := p.client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return true, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, ntfyResponseRead))
	_ = resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return false, nil
	}
	retryable := resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
	return retryable, fmt.Errorf("ntfy returned %s", resp.Status)
}

func (s *Server) notifyAdminQuestion(thread *DiscussionThread) {
	created, err := s.store.CreateAdminQuestionNotification(thread)
	if err != nil {
		log.Printf("admin notification for thread %d failed: %v", thread.ID, err)
		return
	}
	if created {
		s.queueAdminQuestion(thread)
	}
}

func (s *Server) queueAdminQuestion(thread *DiscussionThread) {
	if s.ntfy == nil {
		return
	}
	courseName := ""
	course, err := s.store.GetCourse(thread.CourseYearID, thread.TermID)
	if err != nil {
		log.Printf("ntfy course lookup for thread %d failed: %v", thread.ID, err)
	} else if course != nil {
		courseName = course.CourseName
	}
	if !s.ntfy.enqueue(ntfyEvent{threadID: thread.ID, courseName: courseName}) {
		log.Printf("ntfy queue full or closed; dropped notification for thread %d", thread.ID)
	}
}
