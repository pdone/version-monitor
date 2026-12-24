import { useState } from 'react';
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Plus } from 'lucide-react';
import { useI18nStore } from '@/i18n';
import { Checkbox } from '@/components/ui/checkbox';

interface AddRepoDialogProps {
  onSubmit: (owner: string, repo: string, useGlobalCron: boolean, cronExpression: string) => Promise<void>;
  globalCron: string;
}

function parseGitHubRepo(input: string): { owner: string; repo: string } | null {
  let value = input.trim();
  if (!value) return null;

  // git@github.com:owner/repo.git
  const sshMatch = value.match(/^git@github\.com:(.+)$/i);
  if (sshMatch) value = sshMatch[1];

  // https://github.com/owner/repo
  value = value.replace(/^(https?:\/\/)?(www\.)?github\.com\//i, '');
  // Drop query string / hash
  value = value.split(/[?#]/)[0];

  const segments = value.split('/').filter(Boolean);
  if (segments.length < 2) return null;

  const owner = decodeURIComponent(segments[0]);
  const repo = decodeURIComponent(segments[1]).replace(/\.git$/i, '');

  if (!/^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$/.test(owner)) return null;
  if (!/^[A-Za-z0-9._-]+$/.test(repo) || repo === '.' || repo === '..') return null;

  return { owner, repo };
}

export function AddRepoDialog({ onSubmit, globalCron }: AddRepoDialogProps) {
  const { t } = useI18nStore();
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [repoInput, setRepoInput] = useState('');
  const [useGlobalCron, setUseGlobalCron] = useState(true);
  const [cronExpression, setCronExpression] = useState('0 */6 * * *');
  const [error, setError] = useState('');

  const parsed = parseGitHubRepo(repoInput);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!parsed) {
      setError(t('addRepoDialog.invalidRepoUrl'));
      return;
    }
    setLoading(true);

    try {
      await onSubmit(parsed.owner, parsed.repo, useGlobalCron, useGlobalCron ? globalCron : cronExpression);
      setOpen(false);
      setRepoInput('');
      setUseGlobalCron(true);
      setCronExpression('0 */6 * * *');
    } catch (err: any) {
      setError(err.message || t('repos.addFailed'));
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Button onClick={() => setOpen(true)}>
        <Plus className="mr-2 h-4 w-4" />
        {t('repos.addRepo')}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>{t('addRepoDialog.title')}</DialogTitle>
            <DialogDescription>{t('addRepoDialog.description')}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="repoUrl">{t('addRepoDialog.repoUrl')}</Label>
              <Input
                id="repoUrl"
                name="repoUrl"
                placeholder={t('addRepoDialog.repoUrlPlaceholder')}
                value={repoInput}
                onChange={(e) => {
                  setRepoInput(e.target.value);
                  setError('');
                }}
                required
              />
              <p className="text-xs text-muted-foreground">
                {parsed
                  ? t('addRepoDialog.parsedRepo', { repo: `${parsed.owner}/${parsed.repo}` })
                  : t('addRepoDialog.repoUrlHelp')}
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Checkbox
                id="useGlobalCron"
                checked={useGlobalCron}
                onCheckedChange={(checked) => setUseGlobalCron(checked === true)}
              />
              <Label htmlFor="useGlobalCron" className="cursor-pointer">{t('addRepoDialog.useGlobalCron')}</Label>
            </div>
            {!useGlobalCron && (
              <div className="space-y-2">
                <Label htmlFor="cron">{t('addRepoDialog.cronExpression')}</Label>
                <Input
                  id="cron"
                  name="cron"
                  placeholder="0 */6 * * *"
                  value={cronExpression}
                  onChange={(e) => setCronExpression(e.target.value)}
                  required
                />
                <p className="text-xs text-muted-foreground">
                  {t('addRepoDialog.cronHelp').split('{link}')[0]}
                  <a
                    href="https://crontab.guru"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="text-primary hover:underline"
                  >
                    crontab.guru
                  </a>
                  {t('addRepoDialog.cronHelp').split('{link}')[1]}
                </p>
              </div>
            )}
            {error && <p className="text-sm text-destructive">{error}</p>}
          </div>
          <DialogFooter>
            <Button type="submit" disabled={loading}>
              {loading ? t('addRepoDialog.adding') : t('addRepoDialog.add')}
            </Button>
          </DialogFooter>
        </form>
      </Dialog>
    </>
  );
}
