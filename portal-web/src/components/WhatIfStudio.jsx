import { useMemo, useState } from 'react';
import { cardClass, cardPaddingClass, dangerTextButtonClass, inputClass, primaryButtonClass, selectClass } from '../ui';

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

function dropLowestIds(items, n) {
  const candidates = items
    .filter(countsTowardAverage)
    .map((item) => ({
      id: item.assignmentId ?? item.id,
      maxPoints: item.maxPoints,
      percent: effectiveAssignmentPercent(item),
    }));
  if (n <= 0 || candidates.length <= 1) return new Set();
  candidates.sort((a, b) =>
    a.percent - b.percent || b.maxPoints - a.maxPoints || String(a.id).localeCompare(String(b.id)));
  const dropCount = Math.min(n, candidates.length - 1);
  return new Set(candidates.slice(0, dropCount).map((c) => c.id));
}

function computeCategoryScore(items, schemeKey, dropLowest = 0) {
  let hasEntry = false;
  const dropped = dropLowestIds(items, dropLowest);
  const isDropped = (item) => dropped.has(item.assignmentId ?? item.id);

  switch (schemeKey) {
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

function computeWeightedTotal(categories, bonusPoints = 0) {
  let totalWeight = 0;
  let weightedSum = 0;
  for (const cat of categories) {
    if (cat.schemeKey === 'extra-credit') continue;
    if (cat.hasWeight && cat._score !== null) {
      totalWeight += cat.weightPercent;
      weightedSum += (cat._score / 100) * cat.weightPercent;
    }
  }
  if (totalWeight === 0) return bonusPoints > 0 ? bonusPoints : null;
  return (weightedSum / totalWeight) * 100 + bonusPoints;
}

export function WhatIfStudio({ grades }) {
  const scenarioCategories = grades?.categories?.filter((cat) => cat.schemeKey !== 'extra-credit') || [];
  const bonusPoints = grades?.extraCreditEnabled === false ? 0 : grades?.bonusPoints || 0;
  const [scenarios, setScenarios] = useState([]);
  // WhatIfStudio mounts with grades loaded and remounts per course.
  const [selectedCategory, setSelectedCategory] = useState(() =>
    scenarioCategories.length > 0 ? String(scenarioCategories[0].categoryId) : ''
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
    return computeWeightedTotal(projectedCategories, bonusPoints);
  }, [projectedCategories, bonusPoints]);

  const currentTotal = useMemo(() => {
    return computeWeightedTotal(
      projectedCategories.map((cat) => ({ ...cat, _score: cat._baseScore })),
      bonusPoints
    );
  }, [projectedCategories, bonusPoints]);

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
    if (!scenarioScore.trim() || !Number.isFinite(score) || score < 0 || score > max) {
      setFormError('Enter a score between 0 and the max points.');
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
      <div className={`${cardClass} ${cardPaddingClass}`}>
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="text-lg font-semibold text-gray-900">What-If Studio</h2>
            <p className="text-sm text-gray-500">See how future assignments affect your grade</p>
          </div>
          <div className="grid w-full grid-cols-3 gap-2 sm:flex sm:w-auto sm:items-center sm:justify-end sm:gap-6" aria-live="polite">
            <div className="min-w-0 text-left sm:text-right">
              <div className="text-lg font-semibold text-gray-700 sm:text-xl">{formatPercent(currentTotal)}</div>
              <div className="text-[10px] uppercase tracking-wide text-gray-500 sm:text-xs">Current</div>
            </div>
            <div className="min-w-0 text-left sm:text-right">
              <div className="text-xl font-bold text-blue-700 sm:text-3xl">{formatPercent(projectedTotal)}</div>
              <div className="text-[10px] uppercase tracking-wide text-gray-500 sm:text-xs">Projected</div>
            </div>
            <div className="min-w-0 text-left sm:text-right">
              <div className={`text-base font-semibold sm:text-lg ${totalChange > 0 ? 'text-green-600' : totalChange < 0 ? 'text-red-600' : 'text-gray-700'}`}>
                {formatPointChange(totalChange)}
              </div>
              <div className="text-[10px] uppercase tracking-wide text-gray-500 sm:text-xs">Change</div>
            </div>
          </div>
        </div>
      </div>

      {/* Add Scenario */}
      <form onSubmit={addScenario} noValidate className={`${cardClass} ${cardPaddingClass}`}>
        <h3 className="mb-4 font-semibold text-gray-800">Add Scenario Assignment</h3>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <label className="block">
            <span className="mb-1 block text-xs font-medium text-gray-600">Category</span>
            <select
              value={selectedCategory}
              onChange={(e) => {
                setSelectedCategory(e.target.value);
                setFormError('');
              }}
              className={selectClass}
            >
              {scenarioCategories.map((cat) => (
                <option key={cat.categoryId} value={cat.categoryId}>
                  {cat.categoryName}
                </option>
              ))}
            </select>
          </label>
          <label className="block">
            <span className="mb-1 block text-xs font-medium text-gray-600">Title (optional)</span>
            <input
              type="text"
              placeholder="Scenario 1"
              value={scenarioTitle}
              onChange={(e) => setScenarioTitle(e.target.value)}
              className={inputClass}
            />
          </label>
          <label className="block">
            <span className="mb-1 block text-xs font-medium text-gray-600">Max points</span>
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
              className={inputClass}
            />
          </label>
          <label className="block">
            <span className="mb-1 block text-xs font-medium text-gray-600">Expected score</span>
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
              className={inputClass}
            />
          </label>
        </div>
        {formError && <p role="alert" className="mt-3 text-sm text-red-600">{formError}</p>}
        <button
          type="submit"
          disabled={!selectedCategory}
          className={`${primaryButtonClass} mt-3`}
        >
          Add Scenario
        </button>
      </form>

      {/* Scenario List */}
      {scenarios.length > 0 && (
        <div className={`${cardClass} overflow-hidden`}>
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 px-4 py-4 sm:px-6">
            <h3 className="font-semibold text-gray-800">Scenario Assignments</h3>
            <button
              type="button"
              onClick={clearScenarios}
              className={dangerTextButtonClass}
            >
              Clear all
            </button>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[36rem] text-sm">
              <thead className="bg-gray-50 text-gray-600">
                <tr>
                  <th className="px-4 py-3 text-left font-medium sm:px-6">Title</th>
                  <th className="px-4 py-3 text-left font-medium sm:px-6">Category</th>
                  <th className="whitespace-nowrap px-4 py-3 text-right font-medium sm:px-6">Max</th>
                  <th className="px-4 py-3 text-right font-medium sm:px-6">%</th>
                  <th className="px-4 py-3 text-right font-medium sm:px-6"></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {scenarios.map((s) => (
                  <tr key={s.id} className="bg-blue-50/50">
                    <td className="px-4 py-3 font-medium text-gray-900 sm:px-6">{s.title}</td>
                    <td className="px-4 py-3 text-gray-600 sm:px-6">{s.categoryName}</td>
                    <td className="whitespace-nowrap px-4 py-3 text-right sm:px-6">{s.maxPoints}</td>
                    <td className="whitespace-nowrap px-4 py-3 text-right font-medium sm:px-6">
                      {s._percent !== null ? formatPercent(s._percent) : '—'}
                    </td>
                    <td className="whitespace-nowrap px-4 py-3 text-right sm:px-6">
                      <button
                        onClick={() => removeScenario(s.id)}
                        className={`${dangerTextButtonClass} text-xs`}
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
      <div className={`${cardClass} overflow-hidden`}>
        <div className="border-b border-gray-100 px-4 py-4 sm:px-6">
          <h3 className="font-semibold text-gray-800">Projected Categories</h3>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[32rem] text-sm">
            <thead className="bg-gray-50 text-gray-600">
              <tr>
                <th className="px-4 py-3 text-left font-medium sm:px-6">Category</th>
                <th className="px-4 py-3 text-right font-medium sm:px-6">Weight</th>
                <th className="px-4 py-3 text-right font-medium sm:px-6">Original</th>
                <th className="px-4 py-3 text-right font-medium sm:px-6">Projected</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {projectedCategories.map((cat) => (
                <tr key={cat.categoryId}>
                  <td className="px-4 py-3 sm:px-6">
                    {cat.categoryName}
                    {cat.dropLowest > 0 && (
                      <span className="ml-2 text-xs text-gray-400">
                        drops lowest {cat.dropLowest}
                      </span>
                    )}
                    {cat._scenarioCount > 0 && (
                      <span className="ml-2 text-xs font-medium text-blue-600">
                        +{cat._scenarioCount} scenario{cat._scenarioCount > 1 ? 's' : ''}
                      </span>
                    )}
                  </td>
                  <td className="whitespace-nowrap px-4 py-3 text-right sm:px-6">
                    {cat.weightLabel || '—'}
                  </td>
                  <td className="whitespace-nowrap px-4 py-3 text-right text-gray-500 sm:px-6">
                    {cat._baseScore !== null ? formatPercent(cat._baseScore) : '—'}
                  </td>
                  <td className="whitespace-nowrap px-4 py-3 text-right font-medium sm:px-6">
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
