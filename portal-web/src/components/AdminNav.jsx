import { Link, useLocation, useNavigate } from 'react-router-dom';
import { dangerTextButtonClass, pageClass, widePageClass } from '../ui';
import { AdminNotifications } from './AdminNotifications';
import { CourseSelect } from './CourseSelect';
import { resetDownloads } from '../downloads';

const NAV_LINKS = [
  { to: '/admin', label: 'Overview', exact: true },
  { to: '/admin/materials', label: 'Materials' },
  { to: '/admin/submissions', label: 'Submissions' },
  { to: '/admin/discussion', label: 'Class Q&A' },
  { to: '/admin/activity', label: 'Activity' },
];

// AdminNav is the shared admin header: brand + the same nav links on every
// page (with the active one highlighted), an optional breadcrumb, the
// portal-wide course selector, question notifications, and Sign Out on the right.
export function AdminNav({ courses, selectedKey, onSelectCourse, wide = false, crumb = null }) {
  const navigate = useNavigate();
  const location = useLocation();

  const navClass = (active) =>
    `inline-flex min-h-11 items-center rounded-md px-3 py-1.5 text-sm transition sm:min-h-9 ${
      active ? 'bg-blue-50 text-blue-700 font-medium' : 'text-gray-600 hover:text-gray-900'
    }`;

  const selectCourse = (key) => {
    onSelectCourse(key);
    if (/^\/admin\/discussion\/\d+/.test(location.pathname)) navigate('/admin/discussion', { replace: true });
  };

  return (
    <nav className="border-b border-gray-200 bg-white shadow-sm" aria-label="Teacher portal">
      <div className={`${wide ? widePageClass : pageClass} py-3`}>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-1 items-center gap-3 sm:flex-none"><span className="shrink-0 font-semibold text-gray-800">Grades Admin</span>{crumb && <span className="truncate text-sm text-gray-500">/ {crumb}</span>}</div>
          <div className="flex w-full min-w-0 flex-wrap items-center justify-end gap-2 sm:w-auto sm:gap-3"><CourseSelect courses={courses} value={selectedKey} onChange={selectCourse} /><button onClick={() => { resetDownloads(); sessionStorage.removeItem('adminToken'); navigate('/admin/login'); }} className={dangerTextButtonClass}>Sign Out</button><AdminNotifications onSelectCourse={onSelectCourse} /></div>
        </div>
        <div className="mt-2 flex gap-1 overflow-x-auto pb-1">
          {NAV_LINKS.map((link) => {
            const active = link.exact ? location.pathname === link.to : location.pathname.startsWith(link.to);
            return <Link key={link.to} to={link.to} className={`${navClass(active)} whitespace-nowrap`}>{link.label}</Link>;
          })}
        </div>
      </div>
    </nav>
  );
}
