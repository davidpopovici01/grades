import { useEffect, useState } from 'react';
import { downloadMaterial, getMaterials } from '../api';
import { formatSize } from '../format';
import { resolveCourse } from '../hooks/useCourseSelection';
import { cardClass } from '../ui';

function FileRow({ course, categoryId, file }) {
  const [downloadError, setDownloadError] = useState(null);
  const download = () => {
    setDownloadError(null);
    downloadMaterial(course.courseYearId, course.termId, categoryId, file.name, file.size)
      .catch((err) => setDownloadError(err.message));
  };

  return (
    <div>
      <button
        type="button"
        onClick={download}
        className="flex w-full flex-col gap-1 px-4 py-3 text-left transition hover:bg-gray-50 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-6"
      >
        <span className="min-w-0 break-all text-sm font-medium text-blue-700">{file.name}</span>
        <span className="whitespace-nowrap text-xs text-gray-400 sm:pl-4">
          {formatSize(file.size)} · {new Date(file.modified).toLocaleDateString()}
        </span>
      </button>
      {downloadError && <div className="px-4 pb-3 text-xs text-red-600 sm:px-6" role="alert">{downloadError}</div>}
    </div>
  );
}

function FileGroup({ course, categoryId, title, files }) {
  if (!files || files.length === 0) return null;
  return (
    <div>
      {title && (
        <div className="border-b border-gray-100 bg-gray-50 px-4 py-2 text-xs font-semibold uppercase tracking-wide text-gray-500 sm:px-6">
          {title}
        </div>
      )}
      <div className="divide-y divide-gray-100">
        {files.map((file) => (
          <FileRow key={`${course.courseYearId}:${course.termId}:${categoryId}:${file.name}`} course={course} categoryId={categoryId} file={file} />
        ))}
      </div>
    </div>
  );
}

export function Materials({ selectedCourseKey }) {
  const [courses, setCourses] = useState(null);
  const [error, setError] = useState(null);

  useEffect(() => {
    getMaterials()
      .then((data) => setCourses(data?.courses || []))
      .catch((err) => setError(err.message));
  }, []);

  if (error) {
    return (
      <div className="text-center py-20">
        <div className="text-red-600 mb-2">Failed to load materials</div>
        <div className="text-sm text-gray-500">{error}</div>
      </div>
    );
  }

  if (!courses) {
    return (
      <div className="text-center py-20">
        <div className="text-gray-500">Loading...</div>
      </div>
    );
  }

  if (courses.length === 0) {
    return (
      <div className="text-center py-20">
        <div className="text-gray-500">No materials posted yet.</div>
      </div>
    );
  }

  const course = resolveCourse(courses, selectedCourseKey);

  return (
    <div className="space-y-6">
      <div className={`${cardClass} overflow-hidden`}>
        <div className="border-b border-gray-100 px-4 py-4 sm:px-6">
          <h2 className="font-semibold text-gray-800">{course.courseName}</h2>
          <div className="text-sm text-gray-500">
            {course.courseYearName ? `${course.courseYearName} · ` : ''}{course.termName}
          </div>
        </div>
        <FileGroup
          course={course}
          categoryId=""
          title={course.categories?.length > 0 ? 'General' : null}
          files={course.files}
        />
        {(course.categories || []).map((category) => (
          <FileGroup
            key={category.id}
            course={course}
            categoryId={category.id}
            title={category.name}
            files={category.files}
          />
        ))}
      </div>
    </div>
  );
}
