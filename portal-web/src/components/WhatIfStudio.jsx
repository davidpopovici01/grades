import { useMemo, useState } from 'react';

function formatPercent(value) {
  if (value === null || value === undefined || isNaN(value)) return '—';
  return `${value.toFixed(1)}%`;
}

function formatPointChange(value) {
  if (value === null || value === undefined || isNaN(value)) return '—';
  const rounded = Math.abs(value) < 0.05 ? 0 : value;
  return `${rounded > 0 ? '+' : ''}${rounded.toFixed(1)} pts`;
}

function assignmentHasEntry(item) {
  return item.score !== null && item.score !== undefined || (item.flags?.length > 0);
}

function countsTowardAverage(item) {
  return item.maxPoints > 0 && (item.score !== null && item.score !== undefined || item.flags?.length > 0);
}

function curvedPercent(raw, anchor, lift) {
  if (raw <= 0) return 0;
  return Math.pow(raw, lift) * Math.pow(100, 1 - lift);
}

function recordPercent(item) {
  if (item.score === null || item.score === undefined || item.maxPoints <= 0 || item.flags?.includes('missing')) {
    return 0;
  }
  const raw = (item.score / item.maxPoints) * 100;
  return curvedPercent(raw, item.anchor, item.lift);
}

function completionPercent(item) {
  if (!item.passPercent || item.passPercent <= 0) {
    return recordPercent(item);
  }
  if (item.flags?.includes('missing') || item.score === null || item.score === undefined || item.maxPoints <= 0) {
    return 0;
  }
  const raw = (item.score / item.maxPoints) * 100;
  if (raw < item.passPercent) {
    return 0;
  }
  let out = 100;
  if (item.flags?.includes('redo')) out -= 10;
  if (item.flags?.includes('late')) out -= 10;
  return Math.max(out, 0);
}

function effectiveAssignmentPercent(item) {
  if (item.passPercent > 0) {
    return completionPercent(item);
  }
  let percent = recordPercent(item);
  const hasScore = item.score !== null && item.score !== undefined;
  if (item.flags?.includes('pass') || (hasScore && !item.flags?.includes('missing'))) {
    if (item.flags?.includes('pass')) percent = 100;
    if (item.flags?.includes('redo')) percent -= 10;
    if (item.flags?.includes('late')) percent -= 10;
    percent = Math.max(percent, 0);
  }
  return percent;
}

function effectiveAssignmentPercentForScheme(item, schemeKey) {
  const percent = effectiveAssignmentPercent(
    schemeKey === 'extra-credit' ? { ...item, passPercent: null } : item
  );
  return schemeKey === 'extra-credit' ? Math.max(percent, 100) : percent;
}

function dropLowestIds(items, n, schemeKey) {
  const candidates = items
    .filter((item) => schemeKey === 'extra-credit' || countsTowardAverage(item))
    .map((item) => ({
      id: item.assignmentId ?? item.id,
      maxPoints: item.maxPoints,
      percent: effectiveAssignmentPercentForScheme(item, schemeKey),
    }));
  if (n <= 0 || candidates.length <= 1) return new Set();
  candidates.sort((a, b) =>
    a.percent - b.percent || b.maxPoints - a.maxPoints || String(a.id).localeCompare(String(b.id)));
  const dropCount = Math.min(n, candidates.length - 1);
  return new Set(candidates.slice(0, dropCount).map((c) => c.id));
}

function computeCategoryScore(items, schemeKey, dropLowest = 0) {
  let hasEntry = false;
  const dropped = dropLowestIds(items, dropLowest, schemeKey);
  const isDropped = (item) => dropped.has(item.assignmentId ?? item.id);

  switch (schemeKey) {
    case 'extra-credit': {
      if (items.length === 0) return null;
      let total = 0;
      let count = 0;
      for (const item of items) {
        if (isDropped(item)) continue;
        total += effectiveAssignmentPercentForScheme(item, schemeKey);
        count++;
      }
      return count > 0 ? total / count : null;
    }
    case 'completion': {
      if (items.length === 0) return null;
      let total = 0;
      let count = 0;
      for (const item of items) {
        if (assignmentHasEntry(item)) hasEntry = true;
        if (!countsTowardAverage(item) || isDropped(item)) continue;
        total += effectiveAssignmentPercent(item);
        count++;
      }
      if (!hasEntry || count === 0) return null;
      return total / count;
    }
    case 'total-points': {
      let sum = 0;
      let maxTotal = 0;
      for (const item of items) {
        if (assignmentHasEntry(item)) hasEntry = true;
        if (!countsTowardAverage(item) || isDropped(item)) continue;
        maxTotal += item.maxPoints;
        sum += (effectiveAssignmentPercent(item) / 100) * item.maxPoints;
      }
      if (!hasEntry || maxTotal === 0) return null;
      return (sum / maxTotal) * 100;
    }
    default: {
      if (items.length === 0) return null;
      let total = 0;
      let count = 0;
      for (const item of items) {
        if (assignmentHasEntry(item)) hasEntry = true;
        if (!countsTowardAverage(item) || isDropped(item)) continue;
        total += effectiveAssignmentPercent(item);
        count++;
      }
      if (!hasEntry || count === 0) return null;
      return total / count;
    }
  }
}

function computeWeightedTotal(categories) {
  let totalWeight = 0;
  let weightedSum = 0;
  for (const cat of categories) {
    if (cat.hasWeight && cat._score !== null) {
      totalWeight += cat.weightPercent;
      weightedSum += (cat._score / 100) * cat.weightPercent;
    }
  }
  if (totalWeight === 0) return null;
  return (weightedSum / totalWeight) * 100;
}

export function WhatIfStudio({ grades }) {
  const [scenarios, setScenarios] = useState([]);
  // Default to the first category. WhatIfStudio mounts with grades already
  // loaded and remounts per course (key prop), so an initializer suffices.
  const [selectedCategory, setSelectedCategory] = useState(() =>
    grades?.categories?.length > 0 ? String(grades.categories[0].categoryId) : ''
  );
  const [scenarioTitle, setScenarioTitle] = useState('');
  const [scenarioMax, setScenarioMax] = useState('');
  const [scenarioScore, setScenarioScore] = useState('');
  const [formError, setFormError] = useState('');

  const projectedCategories = useMemo(() => {
    if (!grades) return [];
    return grades.categories.map((cat) => {
      const catScenarios = scenarios.filter((s) => s.categoryId === cat.categoryId);
      const baseAssignments = grades.assignments
        .filter((a) => a.categoryId === cat.categoryId)
        .map((a) => ({
          ...a,
          score: a.score ?? null,
          maxPoints: a.maxPoints,
          anchor: a.anchor,
          lift: a.lift,
          passPercent: a.passPercent,
          flags: a.flags || [],
        }));

      const withScenarios = [...baseAssignments];
      for (const s of catScenarios) {
        withScenarios.push({
          ...s,
          score: s._percent !== null ? (s._percent / 100) * s.maxPoints : null,
          maxPoints: s.maxPoints,
          anchor: s.anchor ?? 100,
          lift: s.lift ?? 1,
          passPercent: s.passPercent ?? null,
          flags: s.flags || [],
        });
      }

      return {
        ...cat,
        _baseScore: computeCategoryScore(baseAssignments, cat.schemeKey, cat.dropLowest || 0),
        _score: computeCategoryScore(withScenarios, cat.schemeKey, cat.dropLowest || 0),
        _scenarioCount: catScenarios.length,
      };
    });
  }, [grades, scenarios]);

  const projectedTotal = useMemo(() => {
    return computeWeightedTotal(projectedCategories);
  }, [projectedCategories]);

  const currentTotal = useMemo(() => {
    return computeWeightedTotal(
      projectedCategories.map((cat) => ({ ...cat, _score: cat._baseScore }))
    );
  }, [projectedCategories]);

  if (!grades) {
    return (
      <div className="text-center py-20">
        <div className="text-gray-500">No grades available for this course.</div>
      </div>
    );
  }

  const totalChange = projectedTotal !== null && currentTotal !== null
    ? projectedTotal - currentTotal
    : null;

  const addScenario = (event) => {
    event.preventDefault();
    const max = Number(scenarioMax);
    const score = Number(scenarioScore);
    const categoryId = Number(selectedCategory);
    const category = grades.categories.find((c) => c.categoryId === categoryId);

    if (!category) {
      setFormError('Choose a category.');
      return;
    }
    if (!scenarioMax.trim() || !Number.isFinite(max) || max <= 0) {
      setFormError('Enter max points greater than 0.');
      return;
    }
    const aboveMax = score > max && category.schemeKey !== 'extra-credit';
    if (!scenarioScore.trim() || !Number.isFinite(score) || score < 0 || aboveMax) {
      setFormError(category.schemeKey === 'extra-credit'
        ? 'Enter a non-negative score.'
        : 'Enter a score between 0 and the max points.');
      return;
    }

    setScenarios((prev) => [
      ...prev,
      {
        id: `scenario-${Date.now()}`,
        title: scenarioTitle.trim() || `Scenario ${prev.length + 1}`,
        categoryId,
        categoryName: category.categoryName,
        maxPoints: max,
        _percent: (score / max) * 100,
        anchor: 100,
        lift: 1,
        passPercent: category.defaultPassPercent > 0 ? category.defaultPassPercent : null,
        flags: [],
      },
    ]);
    setScenarioTitle('');
    setScenarioMax('');
    setScenarioScore('');
    setFormError('');
  };

  const removeScenario = (id) => {
    setScenarios((prev) => prev.filter((s) => s.id !== id));
  };

  const clearScenarios = () => {
    setScenarios([]);
    setFormError('');
  };

  return (
    <div className="space-y-6">
      {/* Projected Total */}
      <div className="bg-white rounded-xl border border-gray-200 p-6 shadow-sm">
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div>
            <h2 className="text-lg font-semibold text-gray-900">What-If Studio</h2>
            <p className="text-sm text-gray-500">See how future assignments affect your grade</p>
          </div>
          <div className="flex items-center justify-between sm:justify-end gap-6" aria-live="polite">
            <div className="text-right">
              <div className="text-xl font-semibold text-gray-700">{formatPercent(currentTotal)}</div>
              <div className="text-xs text-gray-500 uppercase tracking-wide">Current</div>
            </div>
            <div className="text-right">
              <div className="text-3xl font-bold text-blue-700">{formatPercent(projectedTotal)}</div>
              <div className="text-xs text-gray-500 uppercase tracking-wide">Projected</div>
            </div>
            <div className="text-right">
              <div className={`text-lg font-semibold ${totalChange > 0 ? 'text-green-600' : totalChange < 0 ? 'text-red-600' : 'text-gray-700'}`}>
                {formatPointChange(totalChange)}
              </div>
              <div className="text-xs text-gray-500 uppercase tracking-wide">Change</div>
            </div>
          </div>
        </div>
      </div>

      {/* Add Scenario */}
      <form onSubmit={addScenario} noValidate className="bg-white rounded-xl border border-gray-200 p-6 shadow-sm">
        <h3 className="font-semibold text-gray-800 mb-4">Add Scenario Assignment</h3>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          <label className="block">
            <span className="block mb-1 text-xs font-medium text-gray-600">Category</span>
            <select
              value={selectedCategory}
              onChange={(e) => {
                setSelectedCategory(e.target.value);
                setFormError('');
              }}
              className="w-full px-3 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            >
              {grades.categories.map((cat) => (
                <option key={cat.categoryId} value={cat.categoryId}>
                  {cat.categoryName}
                </option>
              ))}
            </select>
          </label>
          <label className="block">
            <span className="block mb-1 text-xs font-medium text-gray-600">Title (optional)</span>
            <input
              type="text"
              placeholder="Scenario 1"
              value={scenarioTitle}
              onChange={(e) => setScenarioTitle(e.target.value)}
              className="w-full px-3 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </label>
          <label className="block">
            <span className="block mb-1 text-xs font-medium text-gray-600">Max points</span>
            <input
              type="number"
              min="0.01"
              step="any"
              required
              value={scenarioMax}
              onChange={(e) => {
                setScenarioMax(e.target.value);
                setFormError('');
              }}
              className="w-full px-3 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </label>
          <label className="block">
            <span className="block mb-1 text-xs font-medium text-gray-600">Expected score</span>
            <input
              type="number"
              min="0"
              max={scenarioMax || undefined}
              step="any"
              required
              value={scenarioScore}
              onChange={(e) => {
                setScenarioScore(e.target.value);
                setFormError('');
              }}
              className="w-full px-3 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </label>
        </div>
        {formError && <p role="alert" className="mt-3 text-sm text-red-600">{formError}</p>}
        <button
          type="submit"
          disabled={!selectedCategory}
          className="mt-3 bg-blue-600 hover:bg-blue-700 text-white font-medium py-2 px-4 rounded-lg transition disabled:opacity-50 disabled:cursor-not-allowed text-sm"
        >
          Add Scenario
        </button>
      </form>

      {/* Scenario List */}
      {scenarios.length > 0 && (
        <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
          <div className="px-6 py-4 border-b border-gray-100 flex items-center justify-between gap-4">
            <h3 className="font-semibold text-gray-800">Scenario Assignments</h3>
            <button
              type="button"
              onClick={clearScenarios}
              className="text-sm font-medium text-red-600 hover:text-red-700"
            >
              Clear all
            </button>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="bg-gray-50 text-gray-600">
                <tr>
                  <th className="text-left px-6 py-3 font-medium">Title</th>
                  <th className="text-left px-6 py-3 font-medium">Category</th>
                  <th className="text-right px-6 py-3 font-medium">Max</th>
                  <th className="text-right px-6 py-3 font-medium">%</th>
                  <th className="text-right px-6 py-3 font-medium"></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {scenarios.map((s) => (
                  <tr key={s.id} className="bg-blue-50/50">
                    <td className="px-6 py-3 font-medium text-gray-900">{s.title}</td>
                    <td className="px-6 py-3 text-gray-600">{s.categoryName}</td>
                    <td className="px-6 py-3 text-right">{s.maxPoints}</td>
                    <td className="px-6 py-3 text-right font-medium">
                      {s._percent !== null ? formatPercent(s._percent) : '—'}
                    </td>
                    <td className="px-6 py-3 text-right">
                      <button
                        onClick={() => removeScenario(s.id)}
                        className="text-red-600 hover:text-red-700 text-xs font-medium"
                      >
                        Remove
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Projected Categories */}
      <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
        <div className="px-6 py-4 border-b border-gray-100">
          <h3 className="font-semibold text-gray-800">Projected Categories</h3>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="bg-gray-50 text-gray-600">
              <tr>
                <th className="text-left px-6 py-3 font-medium">Category</th>
                <th className="text-right px-6 py-3 font-medium">Weight</th>
                <th className="text-right px-6 py-3 font-medium">Original</th>
                <th className="text-right px-6 py-3 font-medium">Projected</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {projectedCategories.map((cat) => (
                <tr key={cat.categoryId}>
                  <td className="px-6 py-3">
                    {cat.categoryName}
                    {cat.dropLowest > 0 && (
                      <span className="ml-2 text-xs text-gray-400">
                        drops lowest {cat.dropLowest}
                      </span>
                    )}
                    {cat._scenarioCount > 0 && (
                      <span className="ml-2 text-xs text-blue-600 font-medium">
                        +{cat._scenarioCount} scenario{cat._scenarioCount > 1 ? 's' : ''}
                      </span>
                    )}
                  </td>
                  <td className="px-6 py-3 text-right">
                    {cat.weightLabel || '—'}
                  </td>
                  <td className="px-6 py-3 text-right text-gray-500">
                    {cat._baseScore !== null ? formatPercent(cat._baseScore) : '—'}
                  </td>
                  <td className="px-6 py-3 text-right font-medium">
                    {cat._score !== null ? (
                      <span className={cat._score > (cat._baseScore || 0) ? 'text-green-600' : cat._score < (cat._baseScore || 0) ? 'text-red-600' : 'text-gray-900'}>
                        {formatPercent(cat._score)}
                      </span>
                    ) : (
                      <span className="text-gray-400">—</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
