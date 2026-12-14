import { courseKey } from '../hooks/useCourseSelection';
import { selectClass } from '../ui';

export function CourseSelect({ courses, value, onChange }) {
  if (!courses || courses.length === 0) return null;
  return (
    <select
      value={value}
      onChange={(e) => onChange(e.target.value)}
      title="Selected course"
      className={`${selectClass} max-w-full sm:w-auto sm:max-w-56`}
    >
      {courses.map((c) => (
        <option key={courseKey(c)} value={courseKey(c)}>
          {c.courseName}{c.courseYearName ? ` · ${c.courseYearName}` : ''} · {c.termName}
        </option>
      ))}
    </select>
  );
}
