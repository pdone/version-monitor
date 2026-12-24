import { lazy } from 'react';
import { BrowserRouter, Routes, Route } from 'react-router';
import { ThemeProvider } from '@/components/ThemeProvider';
import { Layout } from '@/components/Layout';
import { Toaster } from '@/components/ui/toast';
import { AccessGuard } from '@/components/AccessGuard';

const Dashboard = lazy(() => import('@/pages/Dashboard').then(m => ({ default: m.Dashboard })));
const Repos = lazy(() => import('@/pages/Repos').then(m => ({ default: m.Repos })));
const Settings = lazy(() => import('@/pages/Settings').then(m => ({ default: m.Settings })));
const About = lazy(() => import('@/pages/About').then(m => ({ default: m.About })));

function App() {
  return (
    <ThemeProvider defaultTheme="system" storageKey="version-monitor-theme">
      <AccessGuard>
        <BrowserRouter>
          <Routes>
            <Route path="/" element={<Layout />}>
              <Route index element={<Dashboard />} />
              <Route path="repos" element={<Repos />} />
              <Route path="settings" element={<Settings />} />
              <Route path="about" element={<About />} />
            </Route>
          </Routes>
        </BrowserRouter>
      </AccessGuard>
      <Toaster />
    </ThemeProvider>
  );
}

export default App;
