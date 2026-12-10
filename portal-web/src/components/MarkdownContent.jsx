import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

const safeURL = (url) => {
  if (/^(https?:|mailto:)/i.test(url) || url.startsWith('/') || url.startsWith('#')) return url;
  return '';
};

export function MarkdownContent({ children, className = '' }) {
  return (
    <div className={`markdown-body text-sm leading-6 text-gray-800 ${className}`}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        urlTransform={safeURL}
        components={{
          a: ({ children: linkChildren, ...props }) => (
            <a {...props} target="_blank" rel="noreferrer noopener">{linkChildren}</a>
          ),
          img: () => null,
        }}
      >
        {children || ''}
      </ReactMarkdown>
    </div>
  );
}
