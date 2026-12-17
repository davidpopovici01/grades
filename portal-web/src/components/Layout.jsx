import { Link, useLocation, useNavigate } from 'react-router-dom';
import { pageClass, widePageClass } from '../ui';
import { CourseSelect } from './CourseSelect';
import { DiscussionNotifications } from './DiscussionNotifications';

// portalHosts returns the canonical URLs of the two subdomains, or null on
// unrecognized hosts (local dev, custom domains) so links stay same-origin.
function portalHosts() {
  const host = window.location.hostname;
  if (host.startsWith('grades.')) {
    return { grades: `https://${host}`, materials: `https://materials.${host.slice(7)}` };
  }
  if (host.startsWith('materials.')) {
    return { grades: `https://grades.${host.slice(10)}`, materials: `https://${host}` };
  }
  return null;
}

export function Layout({ user, onLogout, courses, selectedCourseKey, onSelectCourse, children }) {
  const location = useLocation();
  const navigate = useNavigate();
  const hosts = portalHosts();
  const onMaterialsHost = window.location.hostname.startsWith('materials.');
  const discussionPath = location.pathname.toLowerCase().replace(/\/+$/, '');
  const discussionPage = discussionPath.startsWith('/discussion');
  const fixedDiscussionPage = discussionPage && discussionPath !== '/discussion/karma';

  const navClass = (active) =>
    `inline-flex min-h-11 items-center whitespace-nowrap rounded-md px-3 py-1.5 transition sm:min-h-9 ${
      active ? 'bg-blue-50 text-blue-700 font-medium' : 'text-gray-600 hover:text-gray-900'
    }`;

  const selectCourse = (key) => {
    onSelectCourse(key);
    if (/^\/discussion\/\d+/.test(location.pathname)) navigate('/discussion', { replace: true });
  };

  return (
    <div className={`min-h-screen bg-gray-50 ${fixedDiscussionPage ? 'flex h-screen h-dvh flex-col overflow-hidden' : ''}`}>
      {user && (
        <nav className="shrink-0 border-b border-gray-200 bg-white shadow-sm" aria-label="Student portal">
          <div className={`${discussionPage ? widePageClass : pageClass} py-3`}>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <span className="font-semibold text-gray-800">Grades Portal</span>
              <div className="flex w-full min-w-0 flex-wrap items-center justify-end gap-2 text-sm sm:w-auto sm:gap-3">
                <CourseSelect courses={courses} value={selectedCourseKey} onChange={selectCourse} />
                {user.username !== 'demo' && <DiscussionNotifications onSelectCourse={onSelectCourse} />}
                <Link to="/change-password" className="inline-flex min-h-11 items-center text-gray-600 hover:text-gray-900 sm:min-h-9">Change Password</Link>
                <span className="hidden text-gray-500 sm:inline">{user.username}</span>
                <button onClick={onLogout} className="inline-flex min-h-11 items-center font-medium text-red-600 hover:text-red-700 sm:min-h-9">Sign Out</button>
              </div>
            </div>
            <div className="mt-2 flex gap-1 overflow-x-auto pb-1 text-sm sm:gap-2">
              {onMaterialsHost && hosts ? <a href={hosts.grades} className={navClass(false)}>Grades</a> : <Link to="/" className={navClass(location.pathname === '/')}>Grades</Link>}
              <Link to="/what-if" className={navClass(location.pathname === '/what-if')}>What-If</Link>
              <Link to="/submissions" className={navClass(location.pathname === '/submissions')}>Submissions</Link>
              <Link to="/discussion" className={navClass(discussionPage)}>Class Q&amp;A</Link>
              {!onMaterialsHost && hosts ? <a href={`${hosts.materials}/materials`} className={navClass(false)}>Materials</a> : <Link to="/materials" className={navClass(location.pathname === '/materials')}>Materials</Link>}
            </div>
          </div>
        </nav>
      )}
      <main className={`${fixedDiscussionPage ? `${widePageClass} flex min-h-0 flex-1 flex-col overflow-y-auto py-4 sm:py-6 lg:overflow-hidden` : discussionPage ? `${widePageClass} py-4 sm:py-6` : `${pageClass} py-6`}`}>
        {children}
      </main>
    </div>
  );
}
