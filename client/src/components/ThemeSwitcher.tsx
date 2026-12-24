import { Moon, Sun, Monitor } from 'lucide-react';
import { useTheme } from './ThemeProvider';
import { useI18nStore } from '@/i18n';

export function ThemeSwitcher() {
  const { theme, setTheme } = useTheme();
  const { t } = useI18nStore();

  const options = [
    { value: 'light' as const, label: t('theme.light'), icon: Sun },
    { value: 'dark' as const, label: t('theme.dark'), icon: Moon },
    { value: 'system' as const, label: t('theme.system'), icon: Monitor },
  ];

  return (
    <div className="flex items-center gap-1 rounded-lg border p-1">
      {options.map((option) => {
        const Icon = option.icon;
        return (
          <button
            key={option.value}
            type="button"
            onClick={() => setTheme(option.value)}
            className={`rounded-md p-1.5 transition-colors ${
              theme === option.value
                ? 'bg-background text-foreground'
                : 'text-muted-foreground hover:text-foreground'
            }`}
            title={option.label}
            aria-label={option.label}
            aria-pressed={theme === option.value}
          >
            <Icon className="h-4 w-4" />
          </button>
        );
      })}
    </div>
  );
}
