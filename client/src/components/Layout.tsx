import { Suspense, useState, useEffect } from 'react';
import { Link, Outlet, useLocation } from 'react-router';
import { LayoutDashboard, GitBranch, Settings, PanelLeftClose, PanelLeft, Menu, Info } from 'lucide-react';
import { cn } from '@/lib/utils';
import { useI18nStore } from '@/i18n';
import { Button } from './ui/button';
import { Dialog } from './ui/dialog';

export function Layout() {
  const location = useLocation();
  const { t } = useI18nStore();
  const [collapsed, setCollapsed] = useState(() => {
    return localStorage.getItem('sidebar-collapsed') === 'true';
  });
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    setMobileOpen(false);
  }, [location.pathname]);

  const navItems = [
    { to: '/', label: t('nav.dashboard'), icon: LayoutDashboard },
    { to: '/repos', label: t('nav.repositories'), icon: GitBranch },
    { to: '/settings', label: t('nav.settings'), icon: Settings },
  ];

  const sidebarContent = (
    <>
      <div className="flex h-14 items-center border-b px-4">
        {!collapsed && (
          <Link to="/" className="flex items-center gap-2 font-semibold flex-1 overflow-hidden">
            <GitBranch className="h-5 w-5 shrink-0" />
            <span className="whitespace-nowrap">Version Monitor</span>
          </Link>
        )}
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn("h-8 w-8 p-0", collapsed && "mx-auto")}
          aria-label={collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')}
          aria-expanded={!collapsed}
          onClick={() => {
            const next = !collapsed;
            setCollapsed(next);
            localStorage.setItem('sidebar-collapsed', String(next));
          }}
        >
          {collapsed ? (
            <PanelLeft className="h-4 w-4" />
          ) : (
            <PanelLeftClose className="h-4 w-4" />
          )}
        </Button>
      </div>
      <nav className="flex-1 space-y-1 p-2">
        {navItems.map((item) => (
          <Link
            key={item.to}
            to={item.to}
            className={cn(
              'flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors',
              location.pathname === item.to
                ? 'bg-background text-foreground'
                : 'text-muted-foreground hover:bg-background hover:text-foreground',
              collapsed && 'justify-center px-0'
            )}
            title={collapsed ? item.label : undefined}
          >
            <item.icon className="h-4 w-4 shrink-0" />
            {!collapsed && <span className="whitespace-nowrap">{item.label}</span>}
          </Link>
        ))}
      </nav>
      <div className="border-t p-2">
        <Link
          to="/about"
          className={cn(
            'flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors',
            location.pathname === '/about'
              ? 'bg-background text-foreground'
              : 'text-muted-foreground hover:bg-background hover:text-foreground',
            collapsed && 'justify-center px-0'
          )}
          title={collapsed ? t('nav.about') : undefined}
        >
          <Info className="h-4 w-4 shrink-0" />
          {!collapsed && <span className="whitespace-nowrap">{t('nav.about')}</span>}
        </Link>
      </div>
    </>
  );

  return (
    <div className="flex h-dvh overflow-hidden">
      <aside
        className={cn(
          'flex flex-col border-r bg-muted transition-all duration-300',
          collapsed ? 'w-16' : 'w-64',
          'max-md:hidden'
        )}
      >
        {sidebarContent}
      </aside>

      <Dialog
        open={mobileOpen}
        onOpenChange={setMobileOpen}
        showCloseButton={false}
        ariaLabel={t('nav.menu')}
        className="m-0 h-dvh max-h-none w-64 max-w-none rounded-none border-0 border-r bg-muted p-0 shadow-none open:flex open:flex-col open:gap-0"
      >
        <div className="flex h-14 items-center border-b px-4">
          <Link to="/" className="flex items-center gap-2 font-semibold flex-1 overflow-hidden">
            <GitBranch className="h-5 w-5 shrink-0" />
            <span className="whitespace-nowrap">Version Monitor</span>
          </Link>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0"
            aria-label={t('nav.closeMenu')}
            onClick={() => setMobileOpen(false)}
          >
            <PanelLeftClose className="h-4 w-4" />
          </Button>
        </div>
        <nav className="flex-1 space-y-1 p-2">
          {navItems.map((item) => (
            <Link
              key={item.to}
              to={item.to}
              className={cn(
                'flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors',
                location.pathname === item.to
                  ? 'bg-background text-foreground'
                  : 'text-muted-foreground hover:bg-background hover:text-foreground'
              )}
            >
              <item.icon className="h-4 w-4 shrink-0" />
              <span className="whitespace-nowrap">{item.label}</span>
            </Link>
          ))}
        </nav>
        <div className="border-t p-2">
          <Link
            to="/about"
            className={cn(
              'flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors',
              location.pathname === '/about'
                ? 'bg-background text-foreground'
                : 'text-muted-foreground hover:bg-background hover:text-foreground'
            )}
          >
            <Info className="h-4 w-4 shrink-0" />
            <span className="whitespace-nowrap">{t('nav.about')}</span>
          </Link>
        </div>
      </Dialog>

      <main className="flex-1 overflow-auto">
        <div className="flex items-center border-b px-4 h-14 md:hidden">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0 mr-2"
            aria-label={t('nav.openMenu')}
            aria-expanded={mobileOpen}
            aria-haspopup="dialog"
            onClick={() => setMobileOpen(true)}
          >
            <Menu className="h-5 w-5" />
          </Button>
          <Link to="/" className="flex items-center gap-2 font-semibold">
            <GitBranch className="h-5 w-5 shrink-0" />
            <span className="whitespace-nowrap">Version Monitor</span>
          </Link>
        </div>
        <div className="container mx-auto p-4 md:p-6 min-h-full">
          <Suspense fallback={null}>
            <Outlet />
          </Suspense>
        </div>
      </main>
    </div>
  );
}
