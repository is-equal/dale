const { NAME, TYPE, VALUE, stepAt, withoutCommand, withoutRawTexts } = require('./line')

// Each entry explains the words that its pattern puts in parentheses. The first entry that has the
// word under the mouse wins, so a longer form comes before a shorter one. `says` comes from the
// description of `page` in website/src/content/docs/reference/. A part of another word, with `isPart`, has
// its own sentence.
const words = [
  { page: 'task', title: 'task', at: /^\s*(task)\s/, says: 'Creates a task: a group of steps that you run by name.' },
  { page: 'lock', title: 'lock', at: new RegExp(`^\\s*task\\s+${NAME}\\s+(lock)\\s`), says: 'Lets only one task with the same lock run at a time on the computer.' },
  { page: 'function', title: 'function', at: /^\s*(function)\s/, says: 'Groups steps that tasks can reuse and call with `run`.' },
  { page: 'help', title: 'help', at: /^\s*(help)\s/, says: 'Describes a task in one sentence, for the list of tasks.' },
  { page: 'include', title: 'include', at: /^\s*(include)\s/, says: 'Brings the tasks and functions from another file into this one.' },
  { page: 'needs-parallel', title: 'needs parallel', at: /^\s*(needs\s+parallel)(?![\w-])/, says: 'Runs several tasks at the same time, before this one starts.' },
  { page: 'needs', title: 'needs', at: /^\s*(needs)\s/, says: 'Says which task has to finish before this one starts.' },

  { page: 'param', title: 'param', at: /^\s*(param)\s/, says: 'Creates a parameter: a value that the person gives when running the task.' },
  { page: 'env-input', title: 'env NAME: type', at: new RegExp(`^\\s*(env)\\s+${NAME}\\s*:(?:[^=]*(=))?`), says: 'Reads an environment variable that already exists on the computer.' },
  { page: 'env-define', title: 'env NAME = value', at: new RegExp(`^\\s*(env)\\s+${NAME}\\s*(=)`), says: 'Sets an environment variable for the commands that follow.' },
  { page: 'env-path', title: 'env PATH', at: /^\s*(env)\s+PATH\s+(prepend|append|remove)(?![\w-])/, says: 'Changes the list of folders where the computer looks for programs.' },
  { page: 'env-path', title: 'env PATH', at: /(?<![\w-])(env)\s+PATH\s+(contains)(?![\w-])/, says: 'Changes the list of folders where the computer looks for programs.' },
  { page: 'env-exists', title: 'env NAME exists', at: new RegExp(`(?<![\\w-])(env)\\s+${NAME}\\s+(exists)(?![\\w-])`), says: 'Checks whether an environment variable is defined, even when it is empty.' },
  { page: 'program', title: 'program … path', at: /(?<![\w-])(program)\s+\S+\s+(path)(?:\s+(default))?(?![\w-])/, says: 'Checks whether a program is installed, or gives its full path.' },
  { page: 'program', title: 'program … exists', at: /(?<![\w-])(program)\s+\S+\s+(exists)(?![\w-])/, says: 'Checks whether a program is installed, or gives its full path.' },
  { page: 'default', title: 'param … = value', at: /^\s*param\s[^:=]*:[^=]*(=)/, says: 'Sets the default value of a parameter, used when the person does not give one.' },
  { page: 'yes-no', title: 'yes or no', at: new RegExp(`^\\s*(?:(?:param|env)\\s+)?${NAME}\\s*:\\s*(yes\\s+or\\s+no)(?![\\w-])`), says: 'Creates a parameter that accepts only two answers: yes or no.' },
  { page: 'list-of', title: 'list of', at: new RegExp(`^\\s*(?:(?:param|env)\\s+)?${NAME}\\s*:\\s*(list\\s+of)\\s`), says: 'Creates a parameter that accepts several values of the same type.' },
  { page: 'text', title: 'text', at: /^\s*(?:param|env)\s[^:=]*:\s*(?:list\s+of\s+)?(text)(?![\w-])/, says: 'Creates a parameter that accepts any text, even a number.' },
  { page: 'number', title: 'number', at: /^\s*(?:param|env)\s[^:=]*:\s*(?:list\s+of\s+)?(number)(?![\w-])/, says: 'Creates a parameter that accepts only a whole number.' },
  { page: 'secret', title: 'secret', at: new RegExp(`^\\s*(?:(?:param|env)\\s+)?${NAME}\\s*:\\s*(?:list\\s+of\\s+)?(secret)(?![\\w-])`), says: 'Receives a password or a token. dale never shows its value, but a program that you call can.' },
  { page: 'version', title: 'version', at: new RegExp(`^\\s*(?:(?:param|env)\\s+)?${NAME}\\s*:\\s*(?:list\\s+of\\s+)?(version)(?![\\w-])(?!\\s+or\\s)`), says: 'Reads a text as a version, so that you can compare it and calculate the next one.' },
  { page: 'json-new', title: 'json', at: new RegExp(`^\\s*(?:(?:param|env)\\s+)?${NAME}\\s*:\\s*(?:list\\s+of\\s+)?(json)(?![\\w-])(?!\\s+or\\s)`), says: 'Builds a JSON from values, with the quotes in the right places.' },
  { page: 'choice', title: 'a or b', at: /(?<=^\s*(?:param|env)\s[^:=]*:[^=]*\s)(or)\s/, says: 'Limits a parameter to the values you list, such as staging or production.' },

  { page: 'on-error', title: 'on error', at: /^\s*(on\s+error)(?![\w-])/, says: 'Says what to do when a command fails: stop, undo something or go on.' },
  { page: 'on-exit', title: 'on exit', at: /^\s*(on\s+exit)(?![\w-])/, says: 'Cleans up when the task exits: on success, on error or on Ctrl-C.' },
  { page: 'fail', title: 'fail', at: /^\s*(fail)\s/, says: 'Stops the task with an error and shows your message.' },
  { page: 'return', title: 'return', at: /^\s*(return)(?=\s|$)/, says: 'Ends a function, which can give a value back, or ends a task early.' },
  { page: 'confirm', title: 'confirm', at: /^\s*(confirm)\s/, says: 'Asks a person to confirm. Nothing below it runs without a yes.' },
  { page: 'print', title: 'print', at: /^\s*(print)\s/, says: 'Shows text on the screen, and then the task goes on.' },
  { page: 'check', title: 'check', at: /^\s*(check)\s/, says: 'Repeats a command until it succeeds, or until a time limit runs out.' },
  { page: 'check', title: 'check', at: /^\s*(interval)\s+\d/, says: 'Repeats a command until it succeeds, or until a time limit runs out.' },
  { page: 'run', title: 'timeout', isPart: true, at: /^\s*(timeout)\s+\d/, says: 'Ends a command that takes too long. In a `check`, it counts all the tries together.' },
  { page: 'spawn', title: 'spawn', at: /^\s*(spawn)(?=\s*\{)/, says: 'Starts programs that keep running, such as a server, and stops them when the task ends.' },
  { page: 'spawn', title: 'spawn', at: /^\s*(name)\s+$/, says: 'Starts programs that keep running, such as a server, and stops them when the task ends.' },
  { page: 'wait', title: 'wait', at: /^\s*(wait)\s*$/, says: 'Keeps the task running until Ctrl-C, after the steps that follow a `spawn`.' },

  { page: 'for', title: 'for … in', at: new RegExp(`^\\s*(for)\\s+${NAME}\\s+(in)\\s(?:\\s*(?:${VALUE}|\\d+)\\s+(to)\\s)?`), says: 'Repeats the same steps in a loop, for each item in a list.' },
  { page: 'skip', title: 'skip', at: /^\s*(skip)\s*$/, says: 'Goes to the next item of a `for`, without the remaining steps of this one.' },
  { page: 'if', title: 'if', at: /^\s*(if)\s/, says: 'Runs the steps in a block only when the answer is yes.' },
  { page: 'else', title: 'else if', at: /^\s*(?:\}\s*)?(else\s+if)(?=\s|$)/, says: 'Says which steps to run when the answer to the `if` is no, or asks another question.' },
  { page: 'else', title: 'else', at: /^\s*(?:\}\s*)?(else)(?=\s|$)/, says: 'Says which steps to run when the answer to the `if` is no, or asks another question.' },
  { page: 'if-else', title: 'value if … else', at: /=\s.*?\s(if)\s(?:.*?\s(else)(?=\s|$))?/, says: 'Chooses one of two values with a question, on a single line.' },
  { page: 'is', title: 'is, is not', at: /(?<![\w-])(is(?:\s+not)?)(?![\w-])/, says: 'Compares two values, to know whether they are equal or different.' },
  { page: 'not', title: 'not', at: /(?<![\w-])(not)(?![\w-])/, says: 'Reverses a question, so the `if` runs when the answer is no.' },
  { page: 'and-or', title: 'and, or', at: /(?<![\w-])(and|or)(?![\w-])/, says: 'Joins two questions in an `if`: with `and`, both must be yes; with `or`, one is enough.' },

  { page: 'nil', title: 'nil', at: /(?<![\w-])(nil)(?![\w-])/, says: 'Says that a field of a JSON does not exist, so that you can ask before using it.' },
  { page: 'compare', title: '< <= > >=', at: /(?<=\s)(<=|>=|<|>)(?=\s)/, says: 'Compares two numbers or two versions, to know which one is larger.' },
  { page: 'compare', title: '< <= > >=', at: /(?<![\w.-])(\d+(?:\.\d+)*\.x)(?![\w.-])/, says: 'Compares two numbers or two versions, to know which one is larger.' },

  { page: 'in-run', title: 'in … run', at: /(?:^|\s)(in)\s(?=(?:.*\s)?run(?:\s|$))/, says: 'Runs a single command inside another folder of the project.' },
  { page: 'in', title: 'in', at: /^\s*(in)\s/, says: 'Runs a block inside another folder, as a cd that ends with the block.' },
  { page: 'quiet', title: 'quiet', at: /(?:^|\s)(quiet)\s+run(?=\s|$)/, says: 'Hides the output of a program, unless the program fails.' },
  { page: 'stdin', title: 'stdin', at: /^\s*(stdin)\s+(?!=)/, says: 'Gives a text to the input of a program, such as a token that must not appear in the command.' },
  { page: 'stdout-file', title: 'stdout file', at: /^\s*(stdout\s+file)(?=\s)/, says: 'Writes the output of a program directly to a file, of any size.' },
  { page: 'run', title: 'run', at: /(?:^|\s)(run)(?=\s|$)/, says: 'Calls a program installed on the computer and, with a name and `=` in front, keeps its output.' },

  { page: 'download', title: 'download … to', at: new RegExp(`^\\s*(download)\\s(?:\\s*(?:${VALUE}\\s+)??(to)(?![\\w-]))?`), says: 'Saves a file from the internet, and keeps the old one if something fails.' },
  { page: 'request', title: 'check request', isPart: true, at: /^\s*check\s+(request)\s/, says: 'Repeats the request until the code is from 200 to 299, or until the `timeout` runs out.' },
  { page: 'request', title: 'request', at: /(?:^|\s=)\s*(request)\s/, says: 'Calls an API, without `curl` or another program.' },
  { page: 'request', title: 'GET, HEAD, OPTIONS, TRACE, QUERY', isPart: true, at: methodOf('GET|HEAD|OPTIONS|TRACE|QUERY'), says: 'The methods that read.' },
  { page: 'request', title: 'POST, PUT, PATCH, DELETE', isPart: true, at: methodOf('POST|PUT|PATCH|DELETE'), says: 'The methods that send or change something.' },
  { page: 'request', title: 'query', isPart: true, at: /^\s*(query)(?=\s*\{)/, says: 'Puts fields after the `?` of the address, and encodes their values.' },
  { page: 'request', title: 'header', isPart: true, at: /^\s*(header)(?=\s*\{)/, says: 'The headers to send, one in each line.' },
  { page: 'request', title: 'body json', isPart: true, at: /^\s*(body\s+json)(?=\s*\{)/, says: 'Sends a new JSON, with one field in each line.' },
  { page: 'request', title: 'body form', isPart: true, at: /^\s*(body\s+form)(?=\s*\{)/, says: 'Sends the fields of a form, as a web page does.' },
  { page: 'request', title: 'body file', isPart: true, at: /^\s*(body\s+file)\s/, says: 'Sends the content of a file of any size.' },
  { page: 'request', title: 'body', isPart: true, at: /^\s*(body)\s(?!\s*[={])/, says: 'Sends a value that already exists.' },
  { page: 'request', title: 'retry', isPart: true, at: /^\s*(retry)\s+\d/, says: 'How many more times to try, if the connection is lost or if the code is 429, 502, 503 or 504.' },
  { page: 'download', title: 'method', isPart: true, at: /^\s*(method)\s(?!\s*[={])/, says: 'The method of the download. Without it, dale uses `GET`.' },
  { page: 'download', title: 'sha256', isPart: true, at: /^\s*(sha256)\s(?!\s*[={])/, says: 'The checksum that the file must have. If the file is already there and is right, dale does not download it again.' },
  { page: 'download', title: 'executable', isPart: true, at: /^\s*(executable)\s*$/, says: 'Lets the file run on macOS and Linux. On Windows it does nothing, because there the `.exe` of the name counts.' },
  { page: 'response', title: 'response', at: new RegExp(`(?<![\\w-])(response)\\s+${VALUE}\\s`), says: 'Reads the answer of a `request`: the code, the body or a header.' },
  { page: 'response', title: 'response … status', isPart: true, at: partOfAnswer('(status)'), says: 'The code of the answer, such as 200 or 404.' },
  { page: 'response', title: 'response … json', isPart: true, at: partOfAnswer('(json)'), says: 'The body of the answer as JSON. Another kind of body stops the task.' },
  { page: 'response', title: 'response … text', isPart: true, at: partOfAnswer('(text)'), says: 'The body of the answer as text.' },
  { page: 'response', title: 'response … header', isPart: true, at: partOfAnswer('(header)(?:\\s+(default))?'), says: 'One header of the answer. If it is missing, the task stops, unless the line has `default`.' },

  { page: 'math', title: '+ - * / % ^', at: new RegExp(`^\\s*${NAME}\\s*=\\s+(?:${VALUE}|\\d+)\\s+([-+*/%^])\\s`), says: 'Calculates with two whole numbers, for example the next build number.' },
  { page: 'math', title: '+ - * / % ^', at: new RegExp(`(?:${VALUE}|(?<![\\w.-])\\d+)\\s+([-+*/%^])\\s+(?:${VALUE}|\\d+)(?=\\s+(?:<=|>=|<|>|is)\\s)`), says: 'Calculates with two whole numbers, for example the next build number.' },
  { page: 'number-value', title: 'name: number =', at: new RegExp(`^\\s*${NAME}\\s*:\\s*(number)\\s*(=)`), says: 'Reads a text as a whole number, so that you can calculate with it.' },
  { page: 'equals', title: '=', at: new RegExp(`^\\s*${NAME}\\s*(?::\\s*${TYPE}\\s*)?(=)(?=\\s|$)`), says: 'Gives a name to a value, for one task or for the whole file.' },
  { page: 'needs-value', title: 'needs … param=value', at: /(?<=[\w-])(=)/, says: 'Passes a value to the task that has to run before this one.' },
  { page: 'add', title: 'list … add', at: dataAction('list', '(add)'), says: 'Adds an item to the end of a list, such as one more option for a command.' },
  { page: 'list-item', title: 'list … item', at: dataAction('list', '(item)'), says: 'Takes one item out of a list, by its position.' },
  { page: 'list-size', title: 'list … size', at: dataAction('list', '(size)'), says: 'Counts the items of a list.' },
  { page: 'list-join', title: 'list … join', at: dataAction('list', '(join)'), says: 'Joins the items of a list into one text, with a separator between them.' },
  { page: 'list-contains', title: 'list … contains', at: dataAction('list', '(contains)'), says: 'Checks whether a list has an item, and answers yes or no.' },
  { page: 'list-sort', title: 'list … sort', at: dataAction('list', '(sort)'), says: 'Puts the items of a list in order.' },
  { page: 'contains', title: 'text contains', at: dataAction('text', '(contains)'), says: 'Checks whether a text contains a word or a piece of text.' },
  { page: 'text-lines', title: 'text lines', at: dataAction('text', '(lines)'), says: 'Splits a text into a list, with one item per line.' },
  { page: 'text-split', title: 'text split', at: dataAction('text', '(split)'), says: 'Splits a text into a list, at each separator, such as a comma.' },
  { page: 'text-find', title: 'text find', at: dataAction('text', '(find)'), says: 'Searches a text and keeps the lines that match a word or a pattern.' },
  { page: 'text-extract', title: 'text extract', at: dataAction('text', '(extract)'), says: 'Takes only the piece that you need out of a text, with a pattern.' },
  { page: 'text-matches', title: 'text matches', at: dataAction('text', '(matches)'), says: 'Checks whether a text follows a pattern, and answers yes or no.' },
  { page: 'text-replace', title: 'text replace', at: dataAction('text', '(replace)(?:.*\\s(with))?'), says: 'Replaces a word or a pattern in a text.' },
  { page: 'text-upper', title: 'text upper', at: dataAction('text', '(upper)'), says: 'Changes a text to uppercase, for example for a variable name.' },
  { page: 'text-lower', title: 'text lower', at: dataAction('text', '(lower)'), says: 'Changes a text to lowercase, for example for a Docker image name.' },
  { page: 'text-trim', title: 'text trim', at: dataAction('text', '(trim)'), says: 'Removes the spaces and line breaks at the start and at the end of a text.' },
  { page: 'text-floor', title: 'text floor', at: dataAction('text', '(floor)'), says: 'Drops the decimals of a number, so that `3.7` becomes 3.' },
  { page: 'text-pad', title: 'text pad', at: dataAction('text', '(pad(?:\\s+(?:left|right))?)(?:\\s+[\\w-]+\\s+(with))?'), says: 'Fills a text up to a size, on the left or on the right, for example with leading zeros.' },

  { page: 'json-where', title: 'json … where', at: jsonAction('get\\s.*?\\s(where)'), says: 'Keeps only the items of a JSON list that match a question.' },
  { page: 'json-get', title: 'json … get', at: jsonAction('(get)(?:\\s.*?\\s(default))?'), says: 'Reads a field from a JSON, in a file or in the answer of a program.' },
  { page: 'json-keys', title: 'json … keys', at: jsonAction('(keys)(?:(?:\\s.*?)?\\s(default))?'), says: 'Lists the names of the fields of a JSON object.' },
  { page: 'json-set', title: 'json … set', at: jsonAction('(set|add|remove)(?:\\s.*?\\s(to))?'), says: 'Changes one field of a JSON file and leaves the rest of the file as it was.' },
  { page: 'json-new', title: 'json { }', at: /(?<![\w-])(json)(?=\s*\{)/, says: 'Builds a JSON from values, with the quotes in the right places.' },
  { page: 'version', title: 'version … major', at: dataAction('version', '(major|minor|patch|prerelease)'), says: 'Reads a text as a version, so that you can compare it and calculate the next one.' },
  { page: 'version-bump', title: 'version … bump', at: dataAction('version', '(bump(?:\\s+(?:major|minor|patch|prerelease|release))?)(?:\\s+(with))?'), says: 'Calculates the next version, by the rules of semver.' },
  { page: 'version-latest', title: 'version … latest', at: dataAction('version', '(latest(?:\\s+with\\s+prerelease)?)(?:\\s+(default))?'), says: 'Finds the largest version in a list, such as the tags of git.' },

  { page: 'now', title: 'now', at: /(?:^|\s)(now)\s/, says: 'Gives the current date and time, as a full date, in seconds or for a file name.' },

  { page: 'file-exists', title: 'file exists', at: dataAction('file', '(exists)'), says: 'Checks whether a file exists and answers yes or no.' },
  { page: 'file-size', title: 'file size', at: dataAction('file', '(size)'), says: 'Gives the size of a file in bytes, for example to find an empty file.' },
  { page: 'file-sha256', title: 'file sha256', at: dataAction('file', '(sha256)'), says: 'Calculates the checksum of a file, to know whether a download is the right one.' },
  { page: 'file-read', title: 'file read', at: dataAction('file', '(read)'), says: 'Reads a whole file as text, to use its content in the task.' },
  { page: 'file-write', title: 'file write', at: dataAction('file', '(write)'), says: 'Writes text to a file and replaces what was there.' },
  { page: 'file-append', title: 'file append', at: dataAction('file', '(append)'), says: 'Adds text to the end of a file and keeps what was already there.' },
  { page: 'file-copy', title: 'file copy', at: dataAction('file', '(copy\\s+to)'), says: 'Copies a file to a new path, and never replaces an existing file.' },
  { page: 'file-move', title: 'file move', at: dataAction('file', '(move\\s+to)'), says: 'Moves a file to another folder, or gives it a new name.' },
  { page: 'file-delete', title: 'file delete', at: dataAction('file', '(delete)'), says: 'Deletes a file. If the file does not exist, that is not an error.' },
  { page: 'folder-exists', title: 'folder exists', at: dataAction('folder', '(exists)'), says: 'Checks whether a folder exists and answers yes or no.' },
  { page: 'folder-list', title: 'folder list', at: dataAction('folder', '(list)'), says: 'Lists the files and folders directly inside a folder.' },
  { page: 'folder-glob', title: 'folder glob', at: dataAction('folder', '(glob)'), says: 'Finds files and folders by name, with a pattern such as `*.ts`.' },
  { page: 'folder-create', title: 'folder create', at: dataAction('folder', '(create)'), says: 'Creates a folder. If the folder already exists, nothing happens.' },
  { page: 'folder-temporary', title: 'folder temporary', at: /=\s+(folder\s+temporary)\s*$/, says: 'Creates an empty folder that dale deletes at the end of the task.' },
  { page: 'folder-copy', title: 'folder copy', at: dataAction('folder', '(copy\\s+to)'), says: 'Copies a folder and everything in it to a new path.' },
  { page: 'folder-move', title: 'folder move', at: dataAction('folder', '(move\\s+to)'), says: 'Moves a folder to another place, or gives it a new name.' },
  { page: 'folder-delete', title: 'folder delete', at: dataAction('folder', '(delete)'), says: 'Deletes a folder and everything in it, but never an empty path.' },

  { page: 'long-text', title: '"""text"""', isInserted: true, at: /(""")/, says: 'Writes a text with several lines, or with many quotes inside.' },
  { page: 'list-value', title: '${list...}', isInserted: true, at: new RegExp(`(\\$\\{${VALUE}\\.\\.\\.\\})`), says: 'Passes each item of a list to a command as a separate argument.' },
  { page: 'value', title: '${name}', isInserted: true, at: new RegExp(`(\\$\\{${VALUE}\\})`), says: 'Puts a value inside a command or inside quoted text.' },
]

// The path in quotes is already blank here, so between the two words there is a name or only spaces.
function dataAction(family, action) {
  return new RegExp(`(?<![\\w-])(${family})\\s+(?:${VALUE}\\s+)?${action}(?![\\w-])`)
}

function jsonAction(action) {
  return new RegExp(`(?<![\\w-])(json)\\s+(?:(file)\\s+|${VALUE}\\s+)?${action}(?![\\w-])`)
}

function methodOf(names) {
  return new RegExp(`(?:(?:^|\\s=|^\\s*check\\s)\\s*request|^\\s*method)\\s+(${names})(?![\\w-])`)
}

function partOfAnswer(part) {
  return new RegExp(`(?<![\\w-])response\\s+${VALUE}\\s+${part}(?![\\w-])`)
}

function wordAt(wholeLine, character) {
  const line = stepAt(wholeLine, character)
  const code = withoutCommand(line)
  // ${name} also has a meaning inside a text and inside a command.
  const inserted = withoutRawTexts(line)
  return words.find(({ at, isInserted }) => hasGroupAt(isInserted ? inserted : code, new RegExp(at, 'dg'), character))
}

function hasGroupAt(code, pattern, character) {
  for (const { indices } of code.matchAll(pattern)) {
    if (indices.slice(1).some((place) => place && character >= place[0] && character <= place[1])) return true
  }
  return false
}

module.exports = { wordAt, words }
