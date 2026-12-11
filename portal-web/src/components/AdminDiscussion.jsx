import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { adminListCourses } from '../api';
import { useCourseSelection } from '../hooks/useCourseSelection';
import { AdminNav } from './AdminNav';
import { DiscussionBoard } from './DiscussionBoard';
import { DiscussionStats } from './DiscussionStats';
import { DiscussionError, DiscussionLoading } from './DiscussionUI';

export function AdminDiscussion({ stats = false }) {
  const [courses, setCourses] = useState(null);
  const [error, setError] = useState('');
  const { selectedKey, selected, setSelectedKey } = useCourseSelection(courses);
  const navigate = useNavigate();

  const loadCourses = useCallback(() => adminListCourses()
    .then((data) => {
      setCourses(data?.courses || []);
      setError('');
    })
    .catch((err) => {
      if (err.status === 401) {
        sessionStorage.removeItem('adminToken');
        navigate('/admin/login');
        return;
      }
      setError(err.message);
    }), [navigate]);

  useEffect(() => {
    if (!sessionStorage.getItem('adminToken')) {
      navigate('/admin/login');
      return;
    }
    loadCourses();
  }, [navigate, loadCourses]);

  return (
    <div className="min-h-screen bg-gray-50">
      <AdminNav courses={courses || []} selectedKey={selectedKey} onSelectCourse={setSelectedKey} wide crumb={stats ? 'Discussion statistics' : 'Class Q&A'} />
      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        {error && <DiscussionError error={error} onRetry={loadCourses} />}
        {!courses && !error ? <DiscussionLoading label="Loading courses…" /> : courses?.length === 0 ? (
          <div className="rounded-xl border border-gray-200 bg-white p-12 text-center text-sm text-gray-500">Publish a course before starting class discussions.</div>
        ) : selected && (stats ? (
          <div className="space-y-5"><Link to="/admin/discussion" className="inline-flex text-sm font-medium text-blue-700 hover:underline">← Back to Class Q&amp;A</Link><DiscussionStats course={selected} admin /></div>
        ) : <DiscussionBoard course={selected} admin />)}
      </main>
    </div>
  );
}
