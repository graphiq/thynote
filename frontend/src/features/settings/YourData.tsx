import { useEffect, useState } from 'preact/hooks';
import { Data, message, type app } from '../../lib/api';
import { confirm, toast } from '../../state/feedback';
import { reloadTree } from '../../state/tree';
import { Icon, type IconName } from '../../ui/Icon';

const fileName = (p: string) => p.split(/[\\/]/).pop() ?? p;

/** Backups, Markdown export and import: getting your notes in and out. */
export function YourData() {
  const [busy, setBusy] = useState<string | null>(null);
  const [status, setStatus] = useState<app.DataStatus | null>(null);
  useEffect(() => void Data.Status().then(setStatus).catch(() => {}), []);
  useEffect(() => {
    if (status?.restored) toast('Restored from your backup. Your previous data was kept beside it.');
  }, [status?.restored]);

  // Runs one action at a time; a cancelled dialog does nothing.
  const run = async (name: string, fn: () => Promise<void>) => {
    setBusy(name);
    try {
      await fn();
    } catch (e) {
      toast(message(e));
    } finally {
      setBusy(null);
    }
  };

  const backup = () =>
    run('backup', async () => {
      const path = await Data.Backup();
      if (path) toast(`Backed up to “${fileName(path)}”`);
    });

  const restore = () =>
    run('restore', async () => {
      const ok = await confirm(
        'Restore from a backup?',
        'Choose a backup',
        'thynote switches to the backup when it restarts. Everything you have now is kept beside it, so nothing is lost.',
      );
      if (!ok) return;
      const created = await Data.RestoreBackup();
      if (!created) return;
      setStatus((s) => ({ ...(s ?? { restored: false }), pending: true }) as app.DataStatus);
      const when = new Date(created).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
      if (await confirm(`The backup from ${when} is ready`, 'Restart now', 'Restart thynote to switch to it, or it switches the next time you open thynote.')) {
        await Data.Restart();
      }
    });

  const exportMd = () =>
    run('export', async () => {
      const r = await Data.ExportMarkdown();
      if (r.dir) toast(`Exported ${r.notes} ${r.notes === 1 ? 'note' : 'notes'}${r.files ? ` and ${r.files} ${r.files === 1 ? 'file' : 'files'}` : ''}${r.locked ? `. ${r.locked} locked ${r.locked === 1 ? 'note was' : 'notes were'} left out` : ''}`);
    });

  const importMd = () =>
    run('import', async () => {
      const r = await Data.ImportMarkdown();
      if (!r.folder) return;
      void reloadTree();
      const skipped = r.skipped ? ` (${r.skipped} skipped: too large or unreadable)` : '';
      toast(r.notes ? `Imported ${r.notes} ${r.notes === 1 ? 'note' : 'notes'} into “${r.folder}”${skipped}` : 'No Markdown or text files in that folder.');
    });

  return (
    <>
      <Row
        title="Back up"
        text="Everything in one .zip: notes, folders, tasks, settings and the files in your notes. Keep it somewhere other than this computer."
        icon="download"
        label="Back up now"
        busy={busy === 'backup'}
        disabled={!!busy}
        onClick={backup}
      />
      <Row
        title="Restore a backup"
        text={status?.pending ? 'A backup is ready. It takes over the next time thynote starts.' : 'Replaces what’s here with a backup. Your current data is kept beside it.'}
        icon="undo"
        label="Restore…"
        busy={busy === 'restore'}
        disabled={!!busy}
        onClick={restore}
      />
      <Row
        title="Export as Markdown"
        text="Every note that isn’t locked as a .md file, in the same folders, with its images. Opens in Obsidian, VS Code or any text editor."
        icon="upload"
        label="Export…"
        busy={busy === 'export'}
        disabled={!!busy}
        onClick={exportMd}
      />
      <Row
        title="Import Markdown"
        text="A folder of .md or .txt files, like an Obsidian vault, becomes a new folder of notes, images included."
        icon="folderPlus"
        label="Import…"
        busy={busy === 'import'}
        disabled={!!busy}
        onClick={importMd}
      />
    </>
  );
}

type RowProps = { title: string; text: string; icon: IconName; label: string; busy: boolean; disabled: boolean; onClick: () => void };

function Row({ title, text, icon, label, busy, disabled, onClick }: RowProps) {
  return (
    <div class="setting">
      <div class="setting-text">
        <span>{title}</span>
        <span class="muted">{text}</span>
      </div>
      <button class="quiet-btn" disabled={disabled} aria-busy={busy} onClick={onClick}>
        <Icon name={icon} size={15} />
        {busy ? 'Working…' : label}
      </button>
    </div>
  );
}
