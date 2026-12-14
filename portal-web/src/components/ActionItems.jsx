import { classifyAction } from '../assignments';

export function ActionItems({ grades }) {
  if (!grades?.assignments?.length) return null;

  const actionable = grades.assignments
    .map((a) => ({ assignment: a, action: classifyAction(a) }))
    .filter((item) => item.action !== null);

  if (actionable.length === 0) return null;

  const items = actionable.map((item) => ({ ...item.assignment, action: item.action }));

  const FLAG_STYLES = {
    missing: 'bg-red-50 text-red-700 border-red-200',
    redo: 'bg-orange-50 text-orange-700 border-orange-200',
    late: 'bg-yellow-50 text-yellow-700 border-yellow-200',
  };

  const FLAG_LABELS = {
    missing: 'Missing',
    redo: 'Redo',
    late: 'Late',
  };

  return (
    <div className="overflow-hidden rounded-xl border border-amber-200 bg-amber-50 shadow-sm">
      <div className="border-b border-amber-200 px-4 py-4 sm:px-6">
        <h3 className="font-semibold text-amber-900">
          Action Items
          <span className="ml-2 text-xs font-normal text-amber-700">
            ({items.length} to address)
          </span>
        </h3>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[32rem] text-sm">
          <thead className="bg-amber-100/50 text-amber-800">
            <tr>
              <th className="px-4 py-3 text-left font-medium sm:px-6">Assignment</th>
              <th className="px-4 py-3 text-left font-medium sm:px-6">Category</th>
              <th className="px-4 py-3 text-left font-medium sm:px-6">Action</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-amber-100">
            {items.sort((a, b) => b.assignmentId - a.assignmentId).map((item) => (
              <tr key={item.assignmentId + item.action}>
                <td className="px-4 py-3 font-medium text-gray-900 sm:px-6">
                  {item.title}
                </td>
                <td className="px-4 py-3 text-gray-600 sm:px-6">{item.categoryName}</td>
                <td className="whitespace-nowrap px-4 py-3 sm:px-6">
                  <span
                    className={`inline-flex items-center rounded border px-2 py-0.5 text-xs font-medium ${FLAG_STYLES[item.action]}`}
                  >
                    {FLAG_LABELS[item.action]}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
