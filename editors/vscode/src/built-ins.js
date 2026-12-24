const builtIns = {
  '@root': 'The full path of the main folder of the project.',
  '@home': 'The full path of your home folder.',
  '@system_temp': 'The full path of the temporary folder of this computer.',
  '@system_cache': 'The full path of the folder where programs keep their cache.',
  '@system': 'The system that the task runs on: `macos`, `linux` or `windows`.',
  '@system_arch':
    'The type of processor that downloads and builds ask for, such as `amd64` or `arm64`. On a Mac with an Apple chip it is `arm64`, also when dale runs under Rosetta.',
  '@system_name':
    'The name of the system, such as `ubuntu`, `debian` or `alpine` on Linux. On the others, `macos` or `windows`.',
  '@system_version':
    'The version of the system, such as `24.04`, `15.2` or `10.0.26100`. It is `nil` on a Linux without versions.',
  '@args': 'The list of what the person types after `--`. In a function, what comes after `--` in the `run` that calls it.',
  '@output': 'The answer of the command. It exists only inside the block of that command.',
  '@pipe':
    'What another program or a file gives to dale, as in `helm template my-app | dale apply`. It goes in `stdin`, or it gets a name with `=`, because its content comes only once.',
  '@exit_code':
    'Inside `on error`, the exit code of the command that failed. A missing program gives 127. Inside `on exit`, the code that the task ends with: 0 is success, 1 is a `fail`, 2 is an error of dale and 130 is Ctrl-C. If a command stopped the task, it is the code of that command.',
  '@status':
    'The code that the server answered, inside the `on error` of a `download` or a `request`. It is 0 if the whole answer did not arrive.',
}

module.exports = { builtIns }
