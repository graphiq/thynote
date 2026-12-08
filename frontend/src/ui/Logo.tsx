// The thynote mark, from the same file as the window icon, drawn in the
// current text colour so it follows the theme.
import raw from '../../public/logo.svg?raw';

const svg = raw
  .replace(/<style>[\s\S]*?<\/style>/, '')
  .replace(/fill="[^"]*"/g, 'fill="currentColor"');

export function Logo({ size = 28 }: { size?: number }) {
  return <span class="logo" style={{ width: size, height: size }} aria-hidden="true" dangerouslySetInnerHTML={{ __html: svg }} />;
}
