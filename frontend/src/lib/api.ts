// One import point for the Go backend. Components never touch wailsjs
// directly, so the transport can change without touching the UI.
import * as Notes from '../../wailsjs/go/app/NotesAPI';
import * as Search from '../../wailsjs/go/app/SearchAPI';
import * as Tasks from '../../wailsjs/go/app/TasksAPI';
import * as Schedule from '../../wailsjs/go/app/ScheduleAPI';
import * as Agent from '../../wailsjs/go/app/AgentAPI';
import * as Settings from '../../wailsjs/go/app/SettingsAPI';
import * as Insights from '../../wailsjs/go/app/InsightsAPI';
import * as Local from '../../wailsjs/go/app/LocalAPI';
import * as MediaFiles from '../../wailsjs/go/app/MediaAPI';
import * as Data from '../../wailsjs/go/app/DataAPI';
import * as Sync from '../../wailsjs/go/app/SyncAPI';
import * as Vault from '../../wailsjs/go/app/VaultAPI';
import { EventsOn } from '../../wailsjs/runtime/runtime';

export { Notes, Search, Tasks, Schedule, Agent, Settings, Insights, Local, MediaFiles, Data, Sync, Vault };
export type {
  agent,
  app,
  llm,
  localai,
  media,
  notes,
  schedule,
  search,
  settings,
  syncer,
  tasks,
  telemetry,
  vault,
} from '../../wailsjs/go/models';

/** Subscribe to a backend event; returns an unsubscribe function. */
export function on<T>(name: string, fn: (data: T) => void): () => void {
  return EventsOn(name, fn as (...data: unknown[]) => void);
}

/** Backend errors arrive as strings or Error objects; normalise them. */
export function message(err: unknown): string {
  if (typeof err === 'string') return err;
  if (err instanceof Error) return err.message;
  return 'Something went wrong.';
}
