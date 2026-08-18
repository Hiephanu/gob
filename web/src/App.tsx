import { useState } from 'react';
import Tasks from './Tasks';
import Jobs from './Jobs';
import Runs from './Runs';

type Tab = 'tasks' | 'jobs' | 'runs';

const TABS: { key: Tab; label: string }[] = [
  { key: 'tasks', label: 'Tasks' },
  { key: 'jobs', label: 'Jobs' },
  { key: 'runs', label: 'Runs' },
];

export default function App() {
  const [tab, setTab] = useState<Tab>('tasks');

  return (
    <div className="app">
      <header className="topbar">
        <div className="brand">
          <span className="logo">⚡</span>
          <div>
            <div className="title">Gob Dashboard</div>
            <div className="subtitle">Distributed Job Scheduler</div>
          </div>
        </div>
        <nav className="tabs">
          {TABS.map((t) => (
            <button
              key={t.key}
              className={`tab ${tab === t.key ? 'active' : ''}`}
              onClick={() => setTab(t.key)}
            >
              {t.label}
            </button>
          ))}
        </nav>
      </header>
      <main className="content">
        {tab === 'tasks' && <Tasks />}
        {tab === 'jobs' && <Jobs />}
        {tab === 'runs' && <Runs />}
      </main>
    </div>
  );
}
