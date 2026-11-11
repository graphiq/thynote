import { render } from 'preact';
import '@fontsource-variable/nunito';
import './styles/tokens.css';
import './styles/base.css';
import { App } from './app';

render(<App />, document.getElementById('app')!);
