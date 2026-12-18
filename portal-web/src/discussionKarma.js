export const KARMA_EARN_RULES = [
  { key: 'questionPublished', label: 'Publish a question', count: 'questions' },
  { key: 'statementPublished', label: 'Publish a statement or discussion', count: 'statements' },
  { key: 'pollPublished', label: 'Publish a poll', count: 'polls' },
  { key: 'answerPublished', label: 'Post an answer', count: 'answers' },
  { key: 'commentPublished', label: 'Post a normal comment', count: 'comments' },
  { key: 'pollParticipation', label: 'Participate in a poll', count: 'pollParticipation' },
  { key: 'questionUpvoteVoter', label: 'Upvote a classmate’s question', count: 'questionUpvotesCast' },
  { key: 'questionUpvoteAuthor', label: 'Receive a question upvote', count: 'questionUpvotesReceived' },
  { key: 'helpfulVoter', label: 'Mark a classmate’s answer Helpful', count: 'helpfulVotesCast' },
  { key: 'helpfulAuthor', label: 'Receive a Helpful vote', count: 'helpfulReceived' },
  { key: 'acceptedAnswerAuthor', label: 'Have an answer accepted', count: 'acceptedAnswers' },
  { key: 'acceptedAnswerAsker', label: 'Accepted answer on your question', count: 'acceptedOnQuestions' },
  { key: 'endorsement', label: 'Receive a teacher endorsement', count: 'endorsements' },
  { key: 'meTooVoter', label: 'Use I have this question too', count: 'meTooCast' },
  { key: 'meTooAuthor', label: 'Receive I have this question too', count: 'meTooReceived' },
  { key: 'emojiReactor', label: 'React to a classmate’s thread', count: 'emojiThreadsReacted' },
  { key: 'emojiAuthor', label: 'Receive emoji reactions', count: 'emojiReactorsReceived' },
  { key: 'followAuthor', label: 'Classmate follows your thread', count: 'followsReceived' },
  { key: 'bookmarkAuthor', label: 'Classmate bookmarks your thread', count: 'bookmarksReceived' },
];

export const KARMA_LOSS_RULES = [
  { key: 'studentDownvote', label: 'Student downvote received', count: 'studentDownvotesReceived' },
  { key: 'teacherDownvote', label: 'Teacher downvote received', count: 'teacherDownvotesReceived' },
  { key: 'downvoteThresholdPenalty', label: 'Question downvote threshold penalty', count: 'downvoteThresholdPenalties' },
  { key: 'restrictionPenalty', label: 'Posting restriction penalty', count: 'restrictionPenalties' },
];

export const KARMA_CONFIGURABLE_LOSS_RULES = KARMA_LOSS_RULES.filter((rule) => rule.key !== 'restrictionPenalty');

export const KARMA_RULES = [...KARMA_EARN_RULES, ...KARMA_LOSS_RULES];

export function karmaCount(student, key) {
  return Number(student?.counts?.[key] ?? student?.[key] ?? 0);
}

export function formatKarmaPoints(value, loss = false) {
  const points = Number(value || 0);
  return `${loss ? '−' : '+'}${points.toLocaleString()}`;
}
