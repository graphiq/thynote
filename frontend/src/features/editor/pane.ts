// The pane a component is in. What's on a note's page reads its note from
// here; "the open note" (state/notes.ts) is whichever pane you're in.
import { createContext } from 'preact';
import { useContext } from 'preact/hooks';
import type { NotePane } from '../../state/notePane';

export const PaneContext = createContext<NotePane>(null!);
export const usePane = () => useContext(PaneContext);
