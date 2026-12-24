// What the simulator shows, from the frames of src/simulator.json. Nothing here decides what a task does.

/** The second that a case shows before a person runs it. dale writes its first line after the second 0. */
export const restSecond = 1

/** The milliseconds between two frames. The first case then takes 4 s, and a motion that starts alone must end in 5 s (WCAG 2.2.2). */
export const stepTime = 170

/** Where each task of one side is in a frame. A side that ended, or that stopped, stays in its last frame. */
export function placesAt(side, tasks, step) {
  const last = side.frames.length - 1
  const { state, free, screen = [], narrow = [] } = side.frames[Math.min(step, last)]
  const inState = (letter) => tasks.filter((_, index) => state[index] === letter).map(({ name }) => name)
  const isLast = step >= last
  return {
    waiting: inState('W'),
    running: inState('R'),
    done: inState('D'),
    short: Math.max(0, -free),
    phase: !isLast ? 'running' : side.stopped ? 'stopped' : 'ended',
    screen,
    narrow,
  }
}

export function lastStep({ dale, make }) {
  return Math.max(dale.frames.length, make.frames.length) - 1
}

/** Who ends a case first, with the numbers for its text. kind is "dale", "make", or "stopped" when make does not fit. */
export function resultOf({ dale, make }) {
  const numbers = {
    dale: dale.seconds,
    make: make.seconds,
    daleMost: mostTogether(dale),
    makeMost: mostTogether(make),
    makeFree: Math.min(...make.frames.map(({ free }) => free)),
  }
  if (dale.stopped) throw new Error('simulator: there is no text for a case where the tasks of dale do not fit')
  if (make.stopped) return { kind: 'stopped', short: make.short, ...numbers }
  if (dale.seconds === make.seconds) throw new Error('simulator: there is no text for a case where dale and make end together')
  return { kind: dale.seconds < make.seconds ? 'dale' : 'make', by: Math.abs(dale.seconds - make.seconds), ...numbers }
}

function mostTogether({ frames }) {
  return Math.max(...frames.map(({ state }) => state.split('R').length - 1))
}

/** The rows that the longest screen needs in a window with this number of columns. */
export function mostRows(cases, form, columns) {
  const rows = (lines = []) => lines.reduce((sum, line) => sum + Math.ceil([...line].length / columns), 0)
  return Math.max(...cases.flatMap(({ dale }) => dale.frames.map((frame) => rows(frame[form]))))
}

/** Puts the values in a text such as "{by} s". A number takes the form of the language, and its unit stays on the same line. */
export function fill(text, values, language) {
  return text.replace(/\} (?=(s|GB)\b)/g, '}\u00a0').replace(/\{(\w+)\}/g, (_, name) => {
    if (values[name] === undefined) throw new Error(`simulator: no value for {${name}}`)
    return values[name].toLocaleString(language)
  })
}
