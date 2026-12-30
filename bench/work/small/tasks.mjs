const tasks = {
  'empty': () => $`/usr/bin/true`,
  'lines': () => $`/usr/bin/seq 1 100000`.pipe(process.stdout),
  'hold': () => $`/bin/sleep 20`,
  'holdquick': () => $`/bin/sleep 3`,
  'p1': () => $`/bin/sleep 1`,
  'p2': () => $`/bin/sleep 1`,
  'p3': () => $`/bin/sleep 1`,
  'p4': () => $`/bin/sleep 1`,
  'p5': () => $`/bin/sleep 1`,
  'p6': () => $`/bin/sleep 1`,
  'p7': () => $`/bin/sleep 1`,
  'p8': () => $`/bin/sleep 1`,
  all: () => Promise.all(['p1', 'p2', 'p3', 'p4', 'p5', 'p6', 'p7', 'p8'].map((n) => tasks[n]())),
  list: () => console.log(Object.keys(tasks).join('\n')),
}
await tasks[process.argv.at(-1)]()
