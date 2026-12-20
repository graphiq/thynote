// The sum at the end of a line of text: "rent is 450+80" → "530".
// A small parser of its own: what someone typed is never run as code.

// The space before, then a number, an operator, or anything else.
// 1,500 and 1 500 group thousands; 1.5 and 1,5 are decimals.
const TOKEN =
  /([^\S\n]*)(?:(\d{1,3}([, \u00A0\u202F])\d{3}(?:\3\d{3})*(?:\.\d+)?(?![\d.,]*\d)|\d+(?:[.,]\d+)?|\.\d+)|(sqrt|[-−–+*×·/÷^%()√])|([^]))/giu;
const MAX_TOKENS = 500; // far past any real sum; keeps nested brackets from overflowing the stack
const MAX_BITS = 100_000n; // about 30,000 digits, worked out in an instant; 9^9^9 would never finish
const MAX_WHOLE = 1n << MAX_BITS;
const SAME: Record<string, string> = { '−': '-', '–': '-', '×': '*', '·': '*', '÷': '/', '√': 'sqrt' };

/** Whole numbers are bigints, exact at any size, until a step gives a fraction. */
type Num = number | bigint;
/** The answer, or in plain words why a real sum has none. */
export type Answer = { text: string; failed?: boolean };
type Token = { number?: Num; op?: string; spaced: boolean };

/** The answer to the sum that text ends with, or null when it doesn't end with one. */
export function calculate(text: string): Answer | null {
  let sum: Token[] = [];
  let before = ''; // what comes right before the sum
  let decimalComma = false;
  for (const [, space, digits, separator, op, other] of text.trimEnd().matchAll(TOKEN)) {
    if (other) {
      sum = [];
      before = other;
      decimalComma = false;
      continue;
    }
    if (digits && !separator && digits.includes(',')) decimalComma = true;
    const plain = separator ? digits.replaceAll(separator, '') : digits?.replace(',', '.');
    const number = plain ? (plain.includes('.') ? Number(plain) : BigInt(plain)) : undefined;
    sum.push({ number, op: op && (SAME[op] ?? op.toLowerCase()), spaced: !!space });
  }
  if (!sum.length || sum.length > MAX_TOKENS) return null;
  // Part of a longer word or number: x2+3, 12:30-5.
  if (!sum[0].spaced && /[\p{L}\p{N}_.,:\uFFFC]/u.test(before)) return null;
  // "x - 5+3" takes 5 away from x; "-5+3" starts with a negative number.
  if (sum[0].op === '-' && sum[1]?.spaced) return null;
  const result = evaluate(sum);
  if (!result) return null;
  if (result.problem) return { text: result.problem, failed: true };
  const answer = format(result.value);
  return { text: decimalComma ? answer.replace('.', ',') : answer };
}

/** Works out the whole of it, or null if it isn't a sum (or is just a number). */
function evaluate(tokens: Token[]): { value: Num; problem: string } | null {
  let i = 0;
  let steps = 0;
  let broken = false; // a number or a bracket is missing
  let problem = ''; // the first step that went wrong says why
  let percent = false; // the last value read was a bare percentage
  const take = (...ops: string[]) => (ops.includes(tokens[i]?.op ?? '') ? tokens[i++].op : undefined);
  const step = (op: string, a: Num, b: Num) => {
    steps++;
    percent = false;
    const result = apply(op, a, b);
    problem ||= trouble(op, a, b, result);
    return result;
  };

  const add = (): Num => {
    let left = multiply();
    for (let op = take('+', '-'); op; op = take('+', '-')) {
      const right = multiply();
      left = step(op, left, percent ? apply('*', left, right) : right); // 150 + 20% adds 20% of 150
    }
    return left;
  };
  const multiply = (): Num => {
    let left = sign();
    for (let op = take('*', '/'); op; op = take('*', '/')) {
      left = step(op, left, sign());
    }
    return left;
  };
  const sign = (): Num => (take('-') ? -sign() : take('+') ? sign() : power());
  const power = (): Num => {
    const base = value();
    return take('^') ? step('^', base, sign()) : base; // right to left, and -2^2 is -4
  };
  const value = (): Num => {
    const n = single();
    percent = !!take('%');
    return percent ? apply('/', n, 100n) : n;
  };
  const single = (): Num => {
    if (take('sqrt')) return step('sqrt', single(), 0n); // sqrt(9), √9
    if (take('(')) {
      const n = add();
      if (!take(')')) broken = true;
      return n;
    }
    const n = tokens[i++]?.number;
    if (n === undefined) broken = true;
    return n ?? 0;
  };

  const total = add();
  return broken || i < tokens.length || !steps ? null : { value: total, problem };
}

function apply(op: string, a: Num, b: Num): Num {
  if (typeof a === 'bigint' && typeof b === 'bigint') {
    if (op === '+') return a + b;
    if (op === '-') return a - b;
    if (op === '*') return capped(a * b);
    if (op === '/' && b && a % b === 0n) return a / b;
    if (op === 'sqrt' && a > 0n && wholeRoot(a) ** 2n === a) return wholeRoot(a);
    if (op === '^' && b >= 0n && b * BigInt(a.toString(2).length) <= MAX_BITS) return a ** b;
  }
  const [x, y] = [Number(a), Number(b)];
  return tidy(op === '+' ? x + y : op === '-' ? x - y : op === '*' ? x * y : op === '/' ? x / y : op === '^' ? x ** y : Math.sqrt(x));
}

/** The square root rounded down, by Newton's method from a first guess above it. */
function wholeRoot(n: bigint): bigint {
  let root = 1n << BigInt(Math.ceil(n.toString(2).length / 2));
  for (let next = (root + n / root) / 2n; next < root; next = (root + n / root) / 2n) root = next;
  return root;
}

const capped = (n: bigint): Num => (n < MAX_WHOLE && n > -MAX_WHOLE ? n : Infinity);

/** Why a step has no answer, or '' when it has one. */
function trouble(op: string, a: Num, b: Num, result: Num): string {
  const [x, y, r] = [Number(a), Number(b), typeof result === 'bigint' ? 1 : result];
  if ((op === '/' && !y) || (op === '^' && !x && y < 0)) return "can't divide by 0";
  if (Number.isNaN(r)) return 'no real answer'; // (-1)^0.5
  if (!Number.isFinite(r)) return 'too big to work out';
  return !r && x && y && op !== '+' && op !== '-' ? 'too small to work out' : '';
}

/** Drops what binary fractions add, at every step: 0.1 + 0.2 is 0.3, and 1 - 0.9 - 0.1 is 0. */
const tidy = (n: number) => (Number.isInteger(n) ? n : Number(n.toPrecision(15)));

/** Whole numbers in full up to 30 digits, fractions to 10 decimals, and the rest as 1.5×10^40. */
function format(n: Num): string {
  if (typeof n === 'bigint') {
    const [, minus, digits] = String(n).match(/(-?)(.+)/)!;
    if (digits.length <= 30) return minus + digits;
    return minus + scientific(Number(`${digits[0]}.${digits.slice(1, 20)}`), digits.length - 1);
  }
  const size = Math.abs(n);
  if (size > Number.MAX_SAFE_INTEGER || (n && size < 1e-6)) return scientific(n);
  return String(size < 0.001 ? Number(n.toPrecision(10)) : Number(n.toFixed(10)));
}

/** n × 10^shift, as 1.5×10^40. */
function scientific(n: number, shift = 0): string {
  const [digits, exponent] = n.toExponential(10).split('e');
  return `${Number(digits)}×10^${Number(exponent) + shift}`;
}
