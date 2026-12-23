const builtIns = {
  root: 'The full path of the main folder of the project.',
  system: 'The system that the task runs on: `macos`, `linux` or `windows`.',
  args: 'The list of what the person types after `--`. In a function, what comes after `--` in the `run` that calls it.',
  output: 'The answer of the command. It exists only inside the block of that command.',
  exit_code:
    'Inside `on error`, the exit code of the command that failed. A missing program gives 127. Inside `on exit`, the code that the task ends with: 0 is success, 1 is a `fail`, 2 is an error of dale and 130 is Ctrl-C. If a command stopped the task, it is the code of that command.',
}

module.exports = { builtIns }
