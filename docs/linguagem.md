# A linguagem dale

A regra exata da linguagem: a gramática, os tipos, a ordem de execução e o comando `dale`. Esta página é para quem constrói a dale. Se o website ou o código discorda dela, vale esta página.

Ela não ensina as palavras. Para isso, abra a [página de cada palavra](../website/src/content/docs/pt-br/reference/index.mdx) no website.

| Pergunta | Seção |
|---|---|
| O que é um texto válido? | [1](#1-o-texto-do-arquivo) |
| Que valores existem, e o que cada ação responde? | [2](#2-nomes-valores-e-tipos) |
| O que roda, em que ordem, e com que código termina? | [3](#3-execução) |
| Que opções, saídas e variáveis o comando tem? | [4](#4-o-comando-dale) |
| Que erro aparece, e quando? | [5](#5-erros-e-avisos) |
| O que acontece com uma palavra de outra versão? | [6](#6-uma-palavra-usada-antes-da-versão-dela) |
| O que não existe, e por quê? | [7](#7-o-que-a-linguagem-não-tem) |

- "Erro" quer dizer: a dale para. O nome entre colchetes, como [no-timeout], é o `id` do erro em [5.2](#52-tabela).
- "Antes de rodar" quer dizer: nenhum programa iniciou e nenhum arquivo mudou.

## 1. O texto do arquivo

### 1.1 Linhas

1. O arquivo é UTF-8. A leitura aceita `\r\n` e trata como `\n`. Um BOM no começo e um tab fora de aspas são erro.
2. Cada passo ocupa uma linha. O recuo não muda o sentido. A tarefa se lê como um roteiro, porque cada linha faz uma coisa.
3. Uma linha vazia não conta. Um `#` no começo da linha, ou depois de um espaço e fora de aspas e de um padrão, começa um comentário, que vai até o fim da linha. Vale também num comando. Um `#` colado a outro sinal é texto: `https://a.com/#b`. Para passar um `#` sozinho, use aspas.
4. Um `\` no fim da linha junta a linha seguinte, com um espaço no lugar dos dois recuos. Vale em qualquer linha. O `--fmt` só escreve essa forma em comandos e listas.
5. A linha depois do `\` não pode ser vazia nem um comentário. Um `\` dentro de um texto não junta linhas. Nada vem depois do `\`, nem um comentário.
6. `{` abre um bloco só como último sinal da linha, sem contar o comentário. `}` fecha o bloco e começa a linha dele. Depois de `}` só pode vir `else`.
7. Um bloco vazio é erro. A exceção é `json { }`, que dá `{}`, ainda em duas linhas.

### 1.2 Sinais

```ebnf
letter   = "A"…"Z" | "a"…"z" ;
digit    = "0"…"9" ;
NAME     = letter { letter | digit | "-" | "_" } ;   (* section 2.1 says which names are valid *)
READY    = "@" NAME ;   (* only a value that dale gives, section 2.1 *)
ENV      = ( letter | "_" ) { letter | digit | "_" } ;
NUMBER   = digit { digit } ;
VERSION  = [ "v" ] NUMBER "." NUMBER [ "." NUMBER [ "." NUMBER ] ] [ PRE ] [ BUILD ]
         | [ "v" ] NUMBER ( PRE [ BUILD ] | BUILD ) ;
PRE      = "-" ident { "." ident } ;
BUILD    = "+" ident { "." ident } ;
ident    = ( letter | digit | "-" ) { letter | digit | "-" } ;
WILD     = NUMBER [ "." NUMBER [ "." NUMBER ] ] ".x" ;
DURATION = NUMBER ( "ms" | "s" | "m" | "h" ) ;
TEXT     = SHORT | LONG ;
SHORT    = '"' { char | escape | value } '"' ;
LONG     = '"""' { char | '"' | line_break | escape | value } '"""' ;
PATTERN  = "/" { patchar | "\" patchar | "\/" | "\\" | value } "/" { "g" | "i" | "m" | "s" } ;
char     = any character except '"', "\" and line break ;   (* "$" follows the rule below *)
patchar  = any character except "/", "\" and line break ;
line_break = any character that ends a line ;
escape   = '\"' | '\\' | '\$' | '\n' | '\t' ;
value    = "${" ( ref | ENV ) "}" ;
spread   = "${" ref "...}" ;
ref      = NAME | READY ;
METHOD   = "GET" | "HEAD" | "OPTIONS" | "TRACE" | "QUERY" | "POST" | "PUT" | "PATCH" | "DELETE" ;
HEADER   = headchar { headchar } ;   (* only in the block of "header" *)
headchar = letter | digit | "!" | "$" | "%" | "&" | "*" | "+" | "-" | "." | "^" | "_" | "`" | "|" | "~" ;
```

- A leitura pega sempre o sinal mais longo. Um número, uma versão ou uma duração termina antes de uma letra: `10MB` é erro.
- Um `\` seguido de um sinal que não está em `escape` é erro [bad-escape].
- **Só existem as aspas duplas.** Um `'` fora de um texto, de um padrão e de um comentário é erro [single-quote], também dentro de uma palavra de comando. O motivo: duas aspas com sentidos diferentes são um erro clássico do Bash.
- **`SHORT`** fica numa linha. **`LONG`** pode ter várias, e aceita `"` sem escape. Os dois trocam `${ }` e têm os mesmos escapes.
- **Fim do `LONG`:** se há mais de três aspas seguidas, as três últimas fecham, e as outras são texto: `"""say "hi""""` dá `say "hi"`.
- **Espaços do `LONG`**, nesta ordem, antes de trocar os valores: a quebra logo depois das aspas que abrem não conta; a quebra antes das aspas que fecham não conta, se elas estão sozinhas na linha; o recuo comum das linhas que não estão vazias sai, contando a linha das aspas que fecham.
- **`PATTERN`** só existe depois de `text NOME` e de `find`, `extract`, `replace` ou `matches`. Em outro lugar, `/` é a conta ou parte de uma palavra. Uma `/` dentro dele é sempre `\/`, também em `[ ]`. Cada letra aparece uma vez. Um padrão vazio é erro. Ele fica entre barras, como no JavaScript, porque assim ninguém confunde um padrão com um texto.
- **`$` em aspas duplas ou num comando:** seguido de letra, número, `_`, `(`, `{` ou de um dos sinais `? @ $ ! # *`, é erro, menos em `value` e `spread`. Nos outros casos é texto: `"^a$"`. Dentro das aspas, `\$` escreve o sinal.
- Dentro de `${ }` só cabe um nome, sem espaço. O `@` de um valor pronto fica dentro: `${@root}`.
- Num `PATTERN`, `$` é o fim do texto ou da linha. Só `${nome}` é trocado, e o valor entra como texto comum, com os sinais de padrão protegidos.
- Uma versão sem tipo ao lado, como `min = 22.4`, é erro. Com ponto, o número só pode ser versão.

### 1.3 Palavras de um comando

Depois de `run`, `check` e `needs`, a dale lê palavras, e não sinais.

```ebnf
words  = word { " " word } ;
word   = part { part } | [ NAME "=" ] spread ;
part   = TEXT | value | plain ;
plain  = any character except space, '"', "'", "$", "\" and  | & ; < > * ? ` { }  ;
```

1. As palavras acabam no fim da linha ou num `{` sozinho no fim dela. Esse `{` abre o bloco.
2. Partes coladas formam um argumento só: `--name="Ana Lima"`, `${registry}/app:"x y"`.
3. `value` nunca se divide. O argumento fica inteiro, mesmo com espaço, aspas ou `;` no valor.
4. `${lista...}` ocupa o argumento inteiro e vira um argumento por item. Uma lista vazia não vira nenhum. `nome=${lista...}` só vale na chamada de uma função ou de um `needs`. Num programa, é erro [whole-argument].
5. `| & ; < > * ?`, crase, `{` e `}` sem aspas são erro [shell-sign]. `?` é erro também numa URL: use aspas.
6. `\` no meio de uma palavra é erro.
7. `--` é uma palavra comum. Na chamada de uma função, ele separa os parâmetros do `@args` dela. Num programa, a dale o passa adiante.
8. A primeira palavra não pode ter a forma `NOME=valor` [assign-in-run].
9. Um `@` sem `${ }` é texto comum, porque ele aparece em muitos comandos: `npm install @scope/pkg`, `user@host`, `curl --data @-`. Só uma palavra inteira igual a um valor pronto, como em `run echo @root`, dá um aviso [warn-ready] que sugere `"${@root}"`.
10. Um shell com um comando dentro é erro [shell-command] em `run`, `check`, `spawn` e `nome = run`:
    - **Os shells:** `sh`, `bash`, `dash`, `zsh`, `ksh` e `fish` com `-c`, também em `-lc` e `-ec`; `pwsh` e `powershell` com `-Command`, `-c` ou `-EncodedCommand`; e `cmd /c` ou `cmd /k` com `|`, `&`, `>` ou `<`. Um caminho na frente, `.exe`, maiúsculas e `/usr/bin/env` não mudam a regra.
    - **Os motivos:** Um shell esconde falhas, como a do primeiro programa de um cano. Um valor dentro do texto vira código. O mesmo texto não funciona nos três sistemas.
    - **O que pode:** um arquivo de script (`run ./deploy.sh`, `run bash ./deploy.sh`), um shell dentro de outro programa (`docker compose exec db sh -c "…"`, `ssh host …`) e `cmd /c start URL`, porque `start` só existe no `cmd`.
    - **O limite:** a regra ajuda quem escreve, e não protege o computador. Um shell fora da lista passa, porque nenhuma lista tem todos.
    - **O cuidado:** a dale entrega cada valor como texto, e ele nunca vira comando. Isso não vale dentro do texto que outro shell lê: em `docker exec web sh -c "echo ${name}"`, o valor vira código.
    - **Quando:** antes de rodar, também se o programa vem de um valor conhecido. Se só um programa dá o valor, a tarefa para naquela linha, mesmo com `on error`.

### 1.4 Gramática

Cada produção em maiúsculas é uma linha. `{` e `}` entre aspas são os sinais do bloco.

```ebnf
file       = { INCLUDE } { TOP } { TASK | FUNCTION } ;
INCLUDE    = "include" TEXT ;
TOP        = env_decl | env_set | env_path | assign ;

TASK       = "task" NAME [ "lock" NAME ] "{" [ HELP ] { param | env_decl } { needs } { step } "}" ;
FUNCTION   = "function" NAME "{" { param | env_decl } { step } "}" ;
HELP       = "help" text ;
param      = "param" NAME ":" param_type [ "=" atom ] ;
env_decl   = "env" ENV ":" env_type [ "=" atom ] ;
needs      = "needs" call | "needs" "parallel" "{" call { call } "}" ;
call       = NAME { NAME "=" word } ;

base       = "text" | "number" | "version" | "secret" | "json" | "yes" "or" "no" ;
choice     = NAME "or" NAME { "or" NAME } ;
value_type = base | "list" "of" base ;
param_type = value_type | choice ;
env_type   = "text" | "number" | "version" | "secret" | "yes" "or" "no" | choice ;

step       = assign | env_set | env_path | command | in_block | check | spawn | "wait"
           | if | for | on_exit | "print" ( atom | "list" ref "join" operand )
           | "confirm" text | "fail" text
           | "skip" | "return" [ atom ] | change | download | request ;

assign     = NAME "=" ( value_expr | math | answer )
           | NAME ":" value_type "=" value_expr ;
env_set    = "env" ENV "=" value_expr ;
env_path   = "env" "PATH" ( "prepend" | "append" | "remove" ) operand ;
value_expr = capture | action | "folder" "temporary" | json_new
           | atom [ "if" question "else" atom ] ;
capture    = [ "in" operand ] "run" words [ "{" timeout "}" ] ;
math       = term ( "+" | "-" | "*" | "/" | "%" | "^" ) term ;
term       = NUMBER | ref ;

text       = TEXT ;
operand    = text | ref ;
atom       = text | NUMBER | VERSION | "yes" | "no" | list | ref ;
list       = "[" [ atom { "," atom } ] "]" ;

command    = [ "in" operand ] [ "quiet" ] "run" words [ run_block ] ;
run_block  = "{" [ stdin ] [ stdout ] [ timeout ] [ on_error ] { step } "}" ;
in_block   = "in" operand "{" step { step } "}" ;
check      = "check" words "{" [ stdin ] [ "interval" DURATION ] timeout [ on_error ] "}"
           | "check" ask "{" [ query ] [ header ] [ body ] [ "interval" DURATION ] timeout [ on_error ] "}" ;
spawn      = "spawn" "{" spawned { spawned } "}" ;
spawned    = [ "in" operand ] "run" words [ "{" "name" text "}" ] ;
stdin      = "stdin" ( "file" operand | atom ) ;
stdout     = "stdout" "file" operand ;
timeout    = "timeout" DURATION ;
on_error   = "on" "error" "{" step { step } "}" ;
on_exit    = "on" "exit" "{" step { step } "}" ;

download   = "download" operand "to" operand [ "{" [ "method" METHOD ] [ query ] [ header ] [ body ]
             [ "sha256" operand ] [ "executable" ] [ retry ] [ timeout ] [ on_error ] "}" ] ;
request    = ask [ "{" [ query ] [ header ] [ body ] [ retry ] [ timeout ] [ on_error ] "}" ] ;
answer     = ask [ "{" [ query ] [ header ] [ body ] [ retry ] [ timeout ] "}" ] ;
ask        = "request" METHOD operand ;
query      = "query" "{" form_field { form_field } "}" ;
header     = "header" "{" HEADER "=" atom { HEADER "=" atom } "}" ;
body       = "body" ( json_new | form | "file" operand | atom ) ;
form       = "form" "{" form_field { form_field } "}" ;
form_field = ( NAME | TEXT ) "=" atom ;
retry      = "retry" NUMBER ;

if         = "if" question block { "}" "else" "if" question block } [ "}" "else" block ] "}" ;
block      = "{" step { step } ;
for        = "for" NAME "in" ( list | action | ref | term "to" term ) "{" step { step } "}" ;

question   = part_q { "and" part_q } | part_q { "or" part_q } ;
part_q     = [ "not" ] ( "(" question ")" | asked ) | comparison ;
asked      = ref | plain_act ;
comparison = left ( "is" [ "not" ] ( WILD | "nil" | atom ) | ( "<" | "<=" | ">" | ">=" ) atom ) ;
left       = ref | NUMBER | math | plain_act ;

action     = plain_act | json_read | "response" ref "header" TEXT "default" ( atom | "nil" )
           | "version" ref "latest" [ "with" "prerelease" ] "default" ( atom | "nil" )
           | "program" program "path" "default" "nil" ;
plain_act  = "file" operand ( "exists" | "size" | "sha256" | "read" )
           | "folder" operand ( "exists" | "list" | "glob" operand )
           | "text" ref text_act
           | "list" ref ( "size" | "item" term | "join" operand | "contains" atom | "sort" )
           | "json" json_from ( "get" TEXT | "keys" [ TEXT ] )
           | "version" ref version_act
           | "program" program ( "exists" | "path" )
           | "env" ENV "exists" | "env" "PATH" "contains" operand
           | "response" ref ( "status" | "json" | "text" | "header" TEXT )
           | "now" TEXT ;
text_act   = "contains" operand | "lines" | "split" operand | "find" ( operand | PATTERN )
           | "extract" PATTERN | "matches" PATTERN
           | "replace" ( operand | PATTERN ) "with" operand | "upper" | "lower" | "trim" | "floor"
           | "pad" ( "left" | "right" ) term "with" TEXT ;
version_act = "bump" ( "major" | "minor" | "patch" | "prerelease" | "release" ) [ "with" TEXT ]
           | "latest" [ "with" "prerelease" ]
           | "major" | "minor" | "patch" | "prerelease" ;
program    = value | plain { plain } ;
json_from  = "file" operand | ref ;
json_read  = "json" json_from ( "get" TEXT | "keys" [ TEXT ] ) [ "where" where ] [ "default" ( atom | "nil" ) ] ;
where      = where_part { "and" where_part } | where_part { "or" where_part } ;
where_part = [ "not" ] "(" where ")" | TEXT ( "is" [ "not" ] | "<" | "<=" | ">" | ">=" ) ( WILD | "nil" | atom ) ;

json_new   = "json" "{" { field } "}" ;
field      = ( NAME | TEXT ) ( "=" ( atom | "nil" ) | "{" { field } "}" ) ;

change     = "file" operand ( ( "write" | "append" ) atom | "delete" | ( "copy" | "move" ) "to" operand )
           | "folder" operand ( "create" | "delete" | ( "copy" | "move" ) "to" operand )
           | "list" NAME "add" atom
           | "json" json_from ( "set" TEXT "to" ( atom | "nil" ) | "add" ( atom | "nil" ) "to" TEXT | "remove" TEXT ) ;
```

### 1.5 Lugar de cada passo

A gramática aceita um `step` em todo bloco. Estas regras dizem onde ele vale. Todas são conferidas antes de rodar.

| Passo | Vale em | Não pode |
|---|---|---|
| `confirm` | corpo da tarefa, ou qualquer lado de um `if` dela | vir depois de um passo, também em outro lado do mesmo `if`. **Uma linha que guarda um valor não conta como passo:** `nome = …`, com `run`, `request`, uma ação ou uma função. Contam: `env NOME = …`, `env PATH …`, `folder temporary`, `list … add`, `download` e um `run` ou `request` solto. Ficar em `for`, função ou bloco de comando |
| `on exit` | corpo da tarefa ou da função | ser o último passo; ficar em `if` ou `for` |
| `spawn` | corpo da tarefa | ficar em `if`, `for`, função ou bloco de comando |
| `wait` | corpo da tarefa, como último passo, com um `spawn` antes | ficar em outro bloco |
| `skip` | dentro de um `for`, em qualquer profundidade | ter um passo depois no mesmo bloco |
| `return` | função, em qualquer bloco dela | ter um passo depois no mesmo bloco |
| `fail` | qualquer bloco | ter um passo depois no mesmo bloco |
| `run`, `file`, `folder`, `now`, `program`, `json file`, `download`, `request`, `response` | tarefa ou função | ficar no topo do arquivo. |

No topo valem: valores escritos, listas, contas, valores prontos, `env`, `valor if … else`, `env NOME exists`, `json { }` e as ações de `text`, `list`, `json` e `version` sobre um valor. 

Só linhas que guardam um valor vêm antes do `confirm`, porque a pergunta mostra o que vai acontecer, e nada acontece antes dela. Se um programa ou um `request` dá um valor e também muda algo, esse cuidado é de quem escreve.

Nenhum comando fica no topo, porque `--help` e `--check` nunca rodam nada.

### 1.6 Pontos com duas leituras

| Texto | Leituras possíveis | Regra |
|---|---|---|
| `file = …`, `check = …` | começo de um passo, ou nome de um valor | sempre o começo de um passo. Como nome é erro [reserved]: veja [2.1](#21-nomes) |
| `if format is text {`, `if format is text x lower {` | opção chamada `text`, ou ação | é a opção se nenhum operando vem depois |
| `x = folder temporary` | valor `temporary` sem verbo, ou pasta nova | no fim da linha é a pasta nova. Com um verbo depois, é o valor |
| `param x: text or html` | tipo `text`, ou opção | uma palavra de tipo seguida de `or` é opção. `yes or no` é sempre o tipo |
| `param x: production` | tipo desconhecido, ou uma opção só | erro. Uma escolha tem duas opções ou mais |
| `if env is a or b` | opção `b`, ou outra pergunta | `or` sempre separa perguntas. O erro sugere `env is b` |
| `if env is prod` | opção `prod`, ou valor `prod` | decide o lado esquerdo. Se ele tem opções, `prod` é opção |
| `if not env is prod` | `not (env is prod)`, ou `(not env) is prod` | erro que sugere `is not`. Com parênteses, vale |
| `if json d get "a" default 1 is 1` | o valor `1`, ou a pergunta `1 is 1`, depois do `default` | erro. Uma ação com `default` ou `where` pede um nome antes |
| `run a {` | argumento `{`, ou bloco | só um `{` sozinho no fim da linha abre o bloco |
| `run a # b` | comentário, ou argumentos | comentário. `run a#b` é um argumento só |
| `text x find /a/`, `y = a / b`, `run /usr/bin/a` | padrão, conta ou caminho | só é padrão depois de `text NOME VERBO` |
| `text x find /a "b" # c/` | aspas e comentário, ou padrão | tudo dentro das barras é o padrão |
| `"""a""""` | aspas a mais, ou texto que termina em `"` | as três últimas fecham |
| `for x in a to b` | lista `a`, ou contagem | com um `to` depois do primeiro valor é a contagem |
| `for x in to` | valor chamado `to`, ou contagem | sem nada depois, é o valor |
| `needs parallel` | tarefa `parallel`, ou bloco | sempre o bloco. Uma tarefa não pode se chamar `parallel` |
| `port-1` | nome, ou conta | nunca uma conta, porque ela tem espaço dos dois lados. É erro, e sugere `port - 1` se `port` é um número (0.2) |
| `v1`, `v1.0` | nome, ou versão | `v1` é nome; `v1.0` é versão |
| `in web run x` | pasta `web`, ou valor `web` | sempre um valor. Uma pasta vai entre aspas |
| `x = run f` antes de um `confirm` | passo, ou linha que guarda um valor | linha que guarda um valor, também se `f` é uma função que muda algo. A dale não sabe o que um programa faz |
| `check request GET x {` | programa ou função `request`, ou um pedido | sempre o pedido. Um programa com esse nome vai entre aspas: `check "request"` (0.3) |
| `body form {`, `body form` | formulário, ou valor chamado `form` | com o `{` é o formulário. Sem ele, é o valor |
| `body json {`, `body data` | JSON novo, ou valor | `json` pede o `{`. Um valor nunca se chama `json`, porque a palavra é reservada |

## 2. Nomes, valores e tipos

### 2.1 Nomes

1. A forma do nome diz o que ele é. Todo nome que a pessoa cria começa com uma letra. A exceção é uma variável de ambiente, que segue `ENV`. Uma maiúscula ou um `-` fora do lugar é erro [bad-name], com o nome certo pronto: `webPort` sugere `web_port`.

   | Nome de | Forma | Motivo |
   |---|---|---|
   | valor, parâmetro, `for` | minúsculas, números e `_`: `web_port` | nunca parece uma variável de ambiente, e `web-port` parece uma conta |
   | tarefa, função, `lock` | minúsculas, números, `-` e `_`: `build-android` | a pessoa os chama como um comando |
   | variável de ambiente | qualquer uma que siga `ENV`, quase sempre em maiúsculas | o programa escolhe o nome, como `TF_VAR_region` e `http_proxy` |

   A regra não vale para uma opção de `choice`, um campo de `json { }` e o `name` de um `spawn`, porque eles são textos e não nomes de valores.
2. **Reservados:** toda palavra que começa um passo, um valor, uma ação, um tipo ou uma linha de um bloco, e as que ligam valores e perguntas: `is`, `not`, `and`, `or`, `else` e `default`. Assim uma palavra da linguagem tem sempre uma leitura só. Um valor, um `param` ou um `for` com esse nome é erro [reserved], com um nome livre pronto: `version` sugere `app_version`. A tabela está em [names.go](../internal/language/syntax/names.go).
   - São, por exemplo, `run`, `check`, `lock`, `stdin`, `timeout`, `env`, `file`, `folder`, `text`, `list`, `json`, `version`, `program`, `number`, `secret`, `now` e `is`. `null`, `true` e `false` também, porque são o `nil`, o `yes` e o `no` de outras linguagens.
   - As palavras de todas as versões já são reservadas, porque assim uma versão nova nunca quebra um arquivo. `download`, `request`, `response`, `retry`, `query`, `header`, `body`, `method`, `sha256` e `executable` são dos passos `download` (0.2) e `request` (0.3). As regras deles estão em [3.13](#313-pedidos-pela-rede).
   - Uma palavra que só vem depois de outra é livre, como `path`, `size` e `lines`, porque o lugar dela nunca se confunde. `name` também é livre: ele começa uma linha de um `spawn`, mas `name =` é sempre um valor.
   - Uma tarefa, uma função, um `lock`, uma opção de `choice`, uma variável de ambiente e um campo de `json { }` podem ter qualquer um desses nomes: `task check` está certo. A exceção é uma tarefa chamada `parallel`.
3. **Valores prontos:** `@root`, `@home`, `@system`, `@system_arch`, `@system_name`, `@system_version`, `@system_temp`, `@system_cache`, `@args`, `@output`, `@pipe`, `@exit_code`, `@status`. O que começa com `@` vem da dale. O `@` tem dois motivos:
   - quem lê sabe, sem cores, o que vem da dale e o que a pessoa criou;
   - um valor pronto novo de uma versão futura nunca quebra um arquivo.

   Criar um nome com `@`, como em `@x = 1` ou `param @x: text`, é erro [ready-value]. O mesmo nome sem `@` é livre: `root = "x"` e `output = run …` estão certos. Um nome desconhecido com `@` é erro [no-value], com o nome mais próximo. Um que chega depois é [too-early], com a versão. `root` sem um valor com esse nome sugere `@root`.

   Não levam `@`: as palavras de um passo, como `run` e `stdin`; `yes`, `no` e `nil`; as opções, como `macos` e `amd64`; e `now`.
4. Nenhum `param` pode se chamar `fmt`, `dry_run`, `env_file` ou `plain`, porque a opção dele seria uma da dale. As outras opções da dale já são palavras reservadas.
5. Duas tarefas ou funções que só mudam em `-` e `_` são erro, e dois `lock` também. Quase sempre um deles é um erro de digitação. Uma variável de ambiente e um valor só dão erro com o nome exatamente igual, então `param port` com `env PORT = "${port}"` está certo.
6. Um nome repetido entre arquivos é erro, para tarefa, função e valor do topo.
7. Uma tarefa e uma função não podem ter o mesmo nome. As duas podem ter o nome de um programa.

### 2.2 Escopo

| Onde o nome nasce | Onde vale | Pode mudar |
|---|---|---|
| topo do arquivo, também de um incluído | todos os arquivos, da linha em diante | não. A exceção é `env NOME: tipo`, que uma tarefa ou função muda com `NOME = valor` |
| `param` | a tarefa ou função | não |
| `NOME = …` numa tarefa ou função | dela, da linha em diante | sim, com o mesmo tipo |
| `for NOME in` | o bloco | não |
| `if`, `on error` ou bloco de comando | o bloco. Vale depois se todos os lados que continuam o criam com o mesmo tipo | sim |

- Uma tarefa ou função não pode criar um nome que já existe no topo.
- Um lado que termina em `fail`, `skip` ou `return` não conta na última linha da tabela.
- Uma função vê os parâmetros e valores dela e os do topo. Não vê os nomes de quem a chamou.
- Um nome criado dentro de um `for` não existe depois dele. Uma mudança num nome de fora continua.
- **Sem uso é erro:** todo valor, `param` e nome de `for` precisa aparecer em algum lugar. Uma variável de `env` conta como usada, porque os programas a recebem. Um valor sem uso é quase sempre um nome digitado errado.
- **Resposta sem uso é erro:** uma ação que dá um valor, ou uma função que devolve um valor, precisa de `nome =`.

### 2.3 Tipos

| Tipo | Valor | Como se escreve |
|---|---|---|
| `text` | qualquer texto UTF-8 | `"…"`, `"""…"""` |
| `number` | inteiro de 0 a 9223372036854775807 | `42` |
| `version` | 1 a 4 números, com `v`, `-pre` e `+build` opcionais | `22.4`, `1.3.0-rc.1` |
| `yes or no` | dois valores | `yes`, `no` |
| escolha | uma das opções | a opção, sem aspas |
| `secret` | um texto que a dale não mostra | não se escreve no arquivo, nem como item de uma lista. O único padrão aceito é `""`, ou `[]` numa `list of secret`. Em `nome: secret = …`, o valor vem de um programa ou de outro nome, como `"Bearer ${TOKEN}"` |
| `json` | um valor JSON já conferido | `json { }`, ou `nome: json = …` |
| `list of T` | itens do mesmo tipo | `["a", "b"]` |

1. O tipo de `nome = …` vem do lado direito. `run`, `file … read` e `json … get` dão texto.
2. O nome de um `for … in 1 to 5` é um `number`. `[]` recebe o tipo do primeiro `add`. Sem nenhum, é lista de texto. `nome = request` não dá nenhum desses tipos, e sim uma resposta, que só `response` lê ([3.15](#315-request-e-response)).
3. Uma lista não contém lista. Uma lista escrita não aceita `nil`.
4. `nome: tipo = …` lê um texto naquele tipo. Espaços e quebras de linha em volta não contam. Com `list of`, converte cada item.
5. Leitura de cada tipo: `number` aceita só algarismos, com zeros à esquerda. `version` recusa qualquer sobra. `yes or no` aceita `yes` e `no`, e também `true` e `false` se vem de JSON. `json` confere o texto inteiro.
6. `env NOME: yes or no` aceita ainda `true`, `false`, `1` e `0`.
7. Um texto que vai a um `param` por `run` ou `needs` é lido no tipo do `param`. Um texto que não serve é erro, antes de rodar se já é conhecido.
8. `${nome}` vira texto: uma versão sai como foi escrita, `yes` sai `yes`, e uma lista é erro.

### 2.4 `nil`

1. `nil` nasce de `default nil`, porque assim só quem pede um valor que pode faltar precisa lidar com ele. Há duas outras origens: `@system_version` e `version … prerelease`.
2. Um nome que veio de `default nil` precisa da pergunta `is nil` antes de ser usado. Sem ela, é erro antes de rodar.
3. A pergunta vale: depois de um `if x is nil` que termina em `fail`, `skip` ou `return`, ou que dá valor a `x`; dentro de `if x is not nil`; no `else` de `if x is nil`; e à direita de `x is not nil and`.
4. `x is VALOR` vale sem a pergunta, e é "não" para `nil`.
5. Perguntar por `nil` num nome que nunca é `nil` é erro.
6. `nil` grava `null` em `json { }`, `set` e `add`. `null` no arquivo é erro que sugere `nil`.
7. `@system_version` não obriga a pergunta. Usar o `nil` dela é erro na hora.

### 2.5 `secret`

1. A dale mostra `${NOME}` no lugar do valor em tudo o que ela escreve: erros, plano, `print`, `fail`, `confirm`, resultado, efeitos e MCP. Dentro de outro texto, só o segredo some.
2. **Um segredo nunca deixa de ser segredo.** O que vem dele também é: as ações de `text`, `list`, `json` e `version`, as contas, `${ }`, um `param`, uma variável e o que uma função devolve, também um número ou um `yes`. Numa lista, só o item secreto some. Um valor novo num nome que é `secret` é segredo. A saída de um programa só é segredo se o nome é `secret` ou parece um (regra 6).
3. **Na saída que passa pela dale,** o valor de um segredo vira `***`: `quiet`, tarefa em paralelo, `spawn`, a saída repetida depois de uma falha e a saída guardada que aparece num erro. Um segredo com menos de 4 letras não é trocado, porque estragaria o texto. A troca vale também quando o segredo cai entre dois pedaços da leitura, ou tem um sinal invisível dentro. O que a tarefa guarda em `nome =` e em `@output` não muda.
4. Num `run` comum, o programa escreve direto no terminal, e a dale não consegue esconder nada. Um argumento de `run` é visível para outros processos; `stdin` não é.
5. Um arquivo que `file … write` ou `append` cria com um segredo só pode ser lido pelo usuário: modo `0600` no macOS e no Linux, e no Windows só o usuário na lista de acesso. Num arquivo que já existe, a dale tira a leitura dos outros.
6. Um nome com `TOKEN`, `SECRET`, `PASSWORD` ou `KEY` como palavra inteira parece um segredo. A dale esconde o valor dele, e o `--check` dá um aviso. A regra vale para um `text` em `env` ou `param`, para `nome = run …`, `env NOME = run …`, `nome = @pipe` e o texto de um `response`. As palavras se separam em `_`. A maiúscula não conta. O aviso olha a palavra inteira, porque `MONKEY` tem `KEY` e não é segredo. A dale não consegue adivinhar um segredo pelo valor, por isso existe o tipo. Com um nome desses e outro tipo, como `env API_KEY: staging or production`, o erro de um valor errado mostra `${API_KEY}` no lugar do valor, porque ele pode ser a chave.
7. `confirm` não aceita um `secret` no texto.

### 2.6 O que é conhecido antes do início

São conhecidos: parâmetros, variáveis de ambiente, valores do topo, valores prontos (menos `@output`, `@pipe`, `@exit_code` e `@status`) e textos, contas e ações de `text` e `list` só sobre eles. Usam só isso: os valores de um `needs`, o padrão de um `param` e o topo do arquivo. O texto de um `confirm`, e o `if` em volta dele, usam também os valores das linhas que vêm antes dele na tarefa.

### 2.7 Condições

1. `and` e `or` no mesmo nível pedem parênteses. A dale avalia da esquerda para a direita e para quando sabe a resposta. Com parênteses, ninguém precisa lembrar qual vem primeiro.
2. `<`, `<=`, `>` e `>=` comparam dois números ou duas versões. Outro tipo é erro antes de rodar.
3. `is` compara valores do mesmo tipo. `22` é número ou versão, conforme o outro lado. `22.x` só vale com `is` e `is not`, contra uma versão.
4. Com escolha, `@system` e `@system_arch` à esquerda, uma palavra à direita é uma opção. Uma opção ganha de um valor com o mesmo nome, com um aviso. Com aspas é erro. As aspas não cabem, porque o lado esquerdo já diz quais são as opções.
5. `@system_name` aceita qualquer nome. Um desconhecido é só um aviso.
6. Uma ação ou conta fica só à esquerda. `run` e uma ação que muda algo são erro. `run` não entra num `if`, porque um programa que falha e uma resposta "não" ficariam iguais.
7. Uma condição com mais de 80 colunas ou mais de duas ações dá um aviso.
8. `valor if pergunta else valor`: os dois lados têm o mesmo tipo.

### 2.8 Ações que dão um valor

| Ação | Resposta | Regras |
|---|---|---|
| [conta](../website/src/content/docs/pt-br/reference/math.mdx) | `number` | `/` dá a parte inteira. Dividir por zero, dar menos que zero e passar do limite param a tarefa. Uma conta por linha |
| [`text … contains X`](../website/src/content/docs/pt-br/reference/contains.mdx) | sim ou não | parte exata. `X` vazio é erro. Um padrão é erro que aponta `matches`, ou `extract` na 0.1 |
| [`text … matches P`](../website/src/content/docs/pt-br/reference/text-matches.mdx) | sim ou não | o padrão acha uma parte do texto. Para o texto inteiro, `^` e `$` |
| [`text … lines`](../website/src/content/docs/pt-br/reference/text-lines.mdx) | lista | separa em `\n` e `\r\n`. A quebra do fim não cria item. Texto vazio dá lista vazia |
| [`text … split X`](../website/src/content/docs/pt-br/reference/text-split.mdx) | lista | `X` não pode ser vazio. Pedaço vazio fica. Texto vazio dá lista vazia |
| [`text … find X`](../website/src/content/docs/pt-br/reference/text-find.mdx) | lista das linhas | texto é parte exata. O padrão olha cada linha sozinha, então `^` e `$` não pedem `m`. Nada achado dá lista vazia |
| [`text … extract P`](../website/src/content/docs/pt-br/reference/text-extract.mdx) | texto; lista com `g` | sem `( )`, a parte achada; com um `( )`, só o pedaço dele. Dois são erro: `(?: )` agrupa sem contar. Sem `g`, não achar para a tarefa. Com `g`, dá `[]` |
| [`text … replace X with Y`](../website/src/content/docs/pt-br/reference/text-replace.mdx) | texto | um texto troca todas as vezes. Um padrão troca a primeira e, com `g`, todas. `Y` é texto comum: `$1` não vale. Não achar é erro |
| [`text … upper`](../website/src/content/docs/pt-br/reference/text-upper.mdx), [`lower`](../website/src/content/docs/pt-br/reference/text-lower.mdx), [`trim`](../website/src/content/docs/pt-br/reference/text-trim.mdx) | texto | `trim` tira espaço, tab e quebra das pontas |
| [`text … floor`](../website/src/content/docs/pt-br/reference/text-floor.mdx) | `number` | descarta os decimais. O separador é `.` |
| [`text … pad left N with "0"`](../website/src/content/docs/pt-br/reference/text-pad.mdx) | texto | aceita `number`. O enchimento tem um caractere. Um texto maior fica igual. `N` vai até 1048576, porque um texto maior só enche a memória |
| [`list … size`](../website/src/content/docs/pt-br/reference/list-size.mdx), [`item N`](../website/src/content/docs/pt-br/reference/list-item.mdx), [`join X`](../website/src/content/docs/pt-br/reference/list-join.mdx) | `number`, item, texto | a posição começa em 0, como no JSON e na maioria das linguagens. Uma que não existe para a tarefa. `join` sempre pede o separador |
| [`list … contains X`](../website/src/content/docs/pt-br/reference/list-contains.mdx) | sim ou não | compara itens inteiros, do mesmo tipo |
| [`list … sort`](../website/src/content/docs/pt-br/reference/list-sort.mdx) | lista | do menor ao maior: texto pelo código de cada letra, com as maiúsculas antes; número pelo tamanho; versão pelo semver. Itens iguais ficam. Lista de sim ou não é erro |
| [`1 to 5`, no `for`](../website/src/content/docs/pt-br/reference/for.mdx) | números | os dois entram. Aceita valores `number`. Se o primeiro é maior, nenhum |
| [`file … exists`](../website/src/content/docs/pt-br/reference/file-exists.mdx), [`folder … exists`](../website/src/content/docs/pt-br/reference/folder-exists.mdx) | sim ou não | cada um só vê o próprio tipo |
| [`file … read`](../website/src/content/docs/pt-br/reference/file-read.mdx) | texto | tira uma quebra do fim, `\n` ou `\r\n`. Um arquivo que não é UTF-8 é erro |
| [`file … size`](../website/src/content/docs/pt-br/reference/file-size.mdx), [`sha256`](../website/src/content/docs/pt-br/reference/file-sha256.mdx) | `number`, texto | bytes; 64 sinais minúsculos. Um arquivo que falta é erro |
| [`folder … list`](../website/src/content/docs/pt-br/reference/folder-list.mdx), [`glob P`](../website/src/content/docs/pt-br/reference/folder-glob.mdx) | lista | ordem alfabética, com caminhos a partir da raiz. Ocultos ficam fora, a não ser que o padrão comece com ponto. `glob` aceita `*` e `**`. Uma pasta que falta é erro; nada achado, não. Um `for` sobre um `glob` vazio, direto ou por um nome, não roda e escreve `▸ migrations/*.sql: no files`, porque um padrão errado passaria em silêncio |
| [`folder temporary`](../website/src/content/docs/pt-br/reference/folder-temporary.mdx) | texto | seção [3.8](#38-lock-spawn-e-pasta-temporária) |
| [`now F`](../website/src/content/docs/pt-br/reference/now.mdx) | texto; `number` com `"seconds"` | sempre em UTC: `"utc"` dá `2026-12-22T17:53:55Z`, `"file"` dá `2026-12-22-175355`, e `"seconds"`, os segundos desde 1970. Na 0.1 só valem `"utc"` e `"file"`, porque `number` chega na 0.2 |
| [`program P exists`, `path`](../website/src/content/docs/pt-br/reference/program.mdx) | sim ou não, texto | usa o `PATH` da tarefa. Nunca acha uma função. Não inicia nada |
| [`env X exists`](../website/src/content/docs/pt-br/reference/env-exists.mdx) | sim ou não | sim também se está vazia. Não pede declaração |
| `response … status`, `json`, `text`, `header "X"` | `number`, `json`, texto, texto | lê a resposta de `nome = request`. Seção [3.15](#315-request-e-response) |
| [`env PATH contains D`](../website/src/content/docs/pt-br/reference/env-path.mdx) | sim ou não | compara pastas inteiras |

**Padrões** usam o RE2, o motor do Go. As letras do fim são as do JavaScript:

| Letra | O que faz |
|---|---|
| `i` | ignora maiúsculas e minúsculas |
| `g` | pega todos, e não só o primeiro. Em `find` e `matches` não muda nada, e dá um aviso |
| `m` | `^` e `$` valem em cada linha. Sem ele, só no começo e no fim do texto |
| `s` | o `.` também pega a quebra de linha |

Com `m` e em `find`, `$` para antes de `\r\n`, e `.` não pega o `\r` do fim.

### 2.9 Ações que mudam algo

| Ação | Regras |
|---|---|
| [`list … add X`](../website/src/content/docs/pt-br/reference/add.mdx) | muda a lista da tarefa. Um tipo diferente é erro |
| [`file … write`](../website/src/content/docs/pt-br/reference/file-write.mdx), [`append`](../website/src/content/docs/pt-br/reference/file-append.mdx) | `append` cria o arquivo. Os dois gravam no próprio arquivo, e não num ao lado, para manter o dono, as permissões e os links dele. Uma lista é erro que sugere `join`. Para a saída de um programa existe `stdout file`, porque um texto fica na memória e precisa ser UTF-8 |
| [`file … copy to`](../website/src/content/docs/pt-br/reference/file-copy.mdx), [`folder … copy to`](../website/src/content/docs/pt-br/reference/folder-copy.mdx), [`file … move to`](../website/src/content/docs/pt-br/reference/file-move.mdx), [`folder … move to`](../website/src/content/docs/pt-br/reference/folder-move.mdx) | a origem existe; o destino não existe. O destino é o caminho completo. `folder copy` leva ocultos e mantém os links de dentro da pasta. Se a origem é um link, copia o conteúdo dela. Uma cópia que falha não deixa nada no destino |
| [`folder … create`](../website/src/content/docs/pt-br/reference/folder-create.mdx) | cria as pastas do caminho. Se já existe, passa. Um arquivo com o nome é erro |
| [`file … delete`](../website/src/content/docs/pt-br/reference/file-delete.mdx), [`folder … delete`](../website/src/content/docs/pt-br/reference/folder-delete.mdx) | o que já falta passa. Um link: apaga só o link. O tipo errado é erro |
| `download … to` | grava um arquivo da internet, e troca o que já existe. Seção [3.14](#314-download) |

**Caminhos.** Usam `/` e partem da raiz do projeto, também dentro de `in`. `~/` no começo é erro.

**Pastas que faltam.** `write`, `append`, `copy to`, `move to`, `stdout file` e `download` criam as pastas do caminho que faltam, como `folder … create`.

1. A dale faz antes as outras conferências da ação, para um erro delas não deixar uma pasta nova.
2. Se ela criou uma pasta, escreve na hora `▸ created the folder build/reports`, porque um erro de digitação no caminho precisa aparecer. É uma linha só, com o caminho inteiro e os segredos escondidos.
3. Se a pasta já existia, não há linha. O resumo final não conta a pasta. `folder … create` não escreve a linha, porque o arquivo já diz que a pasta nasce ali.
4. Uma parte do caminho que é um arquivo é erro [is-file]. A falta de permissão é erro [system-refused].
5. Tarefas em paralelo podem criar a mesma pasta, e nenhuma falha por isso.
6. A pasta fica se a ação ou o programa falha depois, porque outra tarefa já pode usar a pasta.

**Apagar,** e a origem de um `move`, nesta ordem:

1. Monte o caminho com os valores e resolva `..` e links.
2. Um caminho vazio, a raiz do disco e as pastas `@home`, `@system_temp` e `@system_cache` inteiras são erro. A raiz do projeto também é erro. Uma pasta que contém uma dessas também é erro, porque as levaria junto. Os links do caminho são seguidos, menos o último nome.
3. Se o texto tem uma parte fixa antes do primeiro `${ }`, o resultado precisa ficar dentro dela. Um valor pronto conta como parte fixa. Se ela termina no meio de um nome, como `dist/app-`, o nome seguinte a `dist/` precisa começar com `app-`. Isso protege contra uma entrada errada.
4. Dentro do projeto, apague. Dentro de uma `folder temporary` da mesma chamada, apague.
5. Fora do projeto, pergunte com o caminho resolvido, ou exija `--confirm`. É permitido com uma pergunta, porque a dale não limita a pessoa.
6. Um caminho que começa com um valor, como `"${dir}/cache"`, é erro se o valor está vazio, também com `--confirm`, porque ele vira `/cache`. A regra vale também para `write`, `append`, `copy`, `move` e `download`.
7. Na hora de apagar, abra cada pasta do caminho e apague a partir da última. Se uma delas virou um link, é erro, porque a pessoa aprovou outro lugar. `write`, `append`, `copy` e `read` seguem os links, porque um link do projeto pode levar para fora de propósito.

### 2.10 JSON

1. **Origem:** um valor ou `json file "x"`. Comentários e vírgula no fim valem só em `json file`. Uma chave repetida é erro.
2. **Caminho:** `"a.b[0].c"`, com `[-1]` para o último, `['nome.com.ponto']` e `[]` para todos. Não começa com ponto. `${nome}` é sempre um nome só; em `[${i}]`, precisa ser `number`.
3. **`get`** dá o texto sem aspas. Um número sai como está escrito. Um objeto ou uma lista sem `[]` dá o texto JSON. Com `[]`, dá uma lista.
4. **Falta ou `null`** é erro, a não ser com `default`. Um texto vazio, `0` e `false` não faltam. O `default` não cobre JSON inválido nem tipo errado. Com `[]`, ele cobre a lista inteira, e não um campo de um item.
   - A palavra é `default`, e vale também em `version … latest` e `program … path`. `else` faz esperar um `if`, e `or` se confunde com o do `where`.
   - Um `else` no lugar dela é erro [not-expected], com a linha certa pronta.
5. **`where`** pede exatamente um `[]`. Um item sem o campo não combina com `is`, `<` ou `>`, e combina com `is not`. Vem antes do `default`.
6. **`keys`** dá os nomes na ordem do arquivo.
7. **`set`** cria uma chave nova no fim do objeto, que precisa existir. Recusa mudar o tipo; `null` não conta como tipo. **`add`** pede uma lista que existe. **`remove`** do que falta passa. Nenhum dos três aceita `[]`.
8. Em `json file`, só os bytes do trecho mudam. Um objeto ou uma lista nova segue o recuo do arquivo, e fica numa linha só se o vizinho também fica. A dale grava num arquivo ao lado e troca o nome.
9. **`json { }`** dá uma linha só. `number` vira número, `yes` vira `true`, lista vira lista e `json` entra como está. Versão e `secret` viram texto.

### 2.11 Versões

1. A ordem é a do semver. Uma parte que falta vale 0. `+build` não conta, nem no `is`.
2. `bump` pede três números, sem zero à esquerda. O `v` fica e o `+build` sai. O resultado é sempre maior.
3. `bump minor` de `1.3.0-rc.2` dá `1.3.0`. Com `with "rc"`, dá `1.4.0-rc.1`. O primeiro número de teste é 1.
4. `bump prerelease` e `bump release` de uma versão final são erro. `with` só vale em `major`, `minor`, `patch` e `prerelease`.
5. `latest` pede `list of version` e ignora as de teste, a não ser com `with prerelease`. Sem nenhuma, vale o `default` ou é erro.
6. O nome em `with` é o nome de uma versão de teste, como `rc`. Ele tem só letras ASCII, algarismos e hífens ([SemVer 2.0.0](https://semver.org/#spec-item-9), item 9). Ele não é vazio nem só de algarismos, porque a dale acrescenta o número. O `--check` recusa outro nome escrito no arquivo. Um nome que vem de um valor é recusado quando o passo roda.

| De | `bump` | Para |
|---|---|---|
| `v1.2.3` | `major` | `v2.0.0` |
| `1.2.3` | `minor`; `patch` | `1.3.0`; `1.2.4` |
| `1.2.3` | `minor with "rc"` | `1.3.0-rc.1` |
| `1.3.0-rc.9` | `prerelease` | `1.3.0-rc.10` |
| `1.3.0-beta.4` | `prerelease with "rc"` | `1.3.0-rc.1` |
| `1.3.0-rc.2` | `release`, `minor` ou `patch` | `1.3.0` |
| `1.3.0-rc.2` | `major`; `minor with "rc"` | `2.0.0`; `1.4.0-rc.1` |
| `1.2.3` | `prerelease`, `release` | erro [not-prerelease] |
| `1.3.0-rc.1` | `prerelease with "beta"` | erro [bump-back] |
| `22.4`, `24.04.1`, `1.2.3.4` | qualquer um | erro [bump-three] |

## 3. Execução

### 3.1 Da linha de comando ao código de saída

![O caminho de uma chamada: ler, conferir, montar o plano, procurar os programas, perguntar e rodar, com o código de cada saída](diagrams/chamada.svg)

Os números do diagrama são os desta lista.

1. Leia as opções. Uma que não existe é erro.
2. Ache o `tasks.dale` na pasta atual ou na mais próxima acima. A pasta dele é `@root`.
3. Leia o arquivo e os incluídos. Só o `tasks.dale` tem `include`. Um arquivo vai até 1 MB, e um texto montado com `${ }`, até 16 MB, porque um arquivo de um estranho não pode ocupar o computador.
4. Confira a gramática. Se há erro, mostre um por bloco e pare.
5. Confira nomes, tipos, opções, lugares, `nil`, uso, ciclos e recursão do arquivo inteiro. Mostre todos os erros na ordem do arquivo.
6. Ache a tarefa. Leia os parâmetros e o que vem depois de `--`.
7. Leia o ambiente e cada `--env-file`. Confira as variáveis das tarefas e funções alcançadas, e, das declaradas no topo, **só as que o plano usa** ([3.9](#39-ambiente-e-path)).
8. Monte o plano: a tarefa e os `needs` dela, com os valores. A mesma tarefa com os mesmos valores entra uma vez. O plano vai até 1000 tarefas.
9. Com `--dry-run`, mostre o plano com os passos ([4.2](#42-opções)) e saia com 0. Um programa que falta não impede. Nenhuma linha roda.
10. Procure os programas do plano ([3.3](#33-programas)), os arquivos conhecidos de `stdin file` e `body file` que nenhum passo anterior pode criar, e confira os caminhos conhecidos de `delete`. Se uma tarefa lê `@pipe` e nada vem, pare ([3.12](#312-o-que-chega-por-um-cano)).
11. Faça a pergunta ([3.2](#32-a-pergunta)).
12. Rode o plano ([3.4](#34-dependências-e-paralelo)) e as tarefas ([3.5](#35-uma-tarefa)).
13. Mostre a lista final e devolva o código ([3.11](#311-código-de-saída)).

Até a resposta da pergunta, só rodam as linhas que guardam um valor antes de um `confirm`. Os passos 1 a 10 não iniciam nenhum programa. Um erro neles sai com 2, e a resposta "não", com 1.

### 3.2 A pergunta

1. Em cada tarefa do plano com `confirm`, na ordem do plano, rode as linhas que guardam um valor e que vêm antes dele. Elas rodam **antes de todas as tarefas da chamada, também dos `needs`**, do `lock` e da espera por recursos, e também com `--confirm` ou sem terminal. A tarefa guarda os valores e não roda essas linhas de novo. Se uma falha, a chamada para com o código dela, e nada mais rodou. Essas linhas vêm primeiro, porque todas as perguntas da chamada saem juntas.
2. Junte os `confirm` que valem com estes valores e os caminhos conhecidos fora do projeto. Se não há nenhum, siga, e ignore `--confirm`.
3. Com `--confirm`, escreva uma linha por aprovação e siga. A opção aprova a chamada inteira, porque quem a escreve quer ir até o fim. O `--dry-run` mostra as perguntas antes.
4. A resposta vem do terminal, nunca de um cano. Se um cano ocupa a entrada, a dale abre o terminal (`/dev/tty`, ou `CONIN$` no Windows). Uma entrada de `/dev/null` conta como sem terminal.
5. Sem terminal, pare [needs-person]. O erro traz cada pergunta e o próximo passo, que passa pela pessoa. Uma IA que sabe o que mostrar pergunta à pessoa, em vez de inventar um caminho.
6. Mostre o plano e faça **uma** pergunta. `y`, `Y` e `yes` aprovam. Qualquer outra resposta sai com 1 e diz que nada rodou.

Um caminho que só um passo conhece gera uma pergunta naquela linha, uma por item de `for`. Em paralelo, a dale pergunta uma por vez, e a saída das outras tarefas espera. `quiet` não esconde a pergunta.

### 3.3 Programas

- Antes do primeiro passo, a dale procura cada programa das tarefas do plano e das funções delas.
- **Não procura antes:** um programa dentro de um `if`; um chamado com `on error`; um que a tarefa pergunta com `program … exists` ou `path`; um `run ${nome}` com valor ainda desconhecido; e todos, se um `env PATH` usa uma pasta ainda desconhecida. Esses são procurados na linha deles.
- Um nome com `/` parte da pasta em que o comando roda. Sem `/`, vale o `PATH` da tarefa. No Windows, a dale tenta as extensões de `PATHEXT`. Uma pasta relativa que veio no `PATH` do sistema é ignorada, porque rodaria um programa da pasta atual.
- Num `run ${nome}`, o valor é sempre um programa, nunca uma função.
- Com o nome escrito, uma função do projeto ganha de um programa.

### 3.4 Dependências e paralelo

1. Uma tarefa pode ter várias linhas `needs`, com ou sem `parallel`. Elas rodam de cima para baixo: uma linha só começa quando a de cima terminou bem. A tarefa começa depois da última. A ordem vale para quem pediu: se outra tarefa do plano pede a mesma, ela roda uma vez, no primeiro pedido que chega. A ordem é a do arquivo, porque é a ordem em que uma pessoa lê.
2. Uma tarefa pronta primeiro pega o `lock`, depois espera memória e CPU, e então começa. Quem espera o `lock` não reserva recursos.
3. **Uma falha só impede quem precisa da tarefa que falhou.** Vale também num bloco dentro de outro e numa tarefa que dois blocos pedem.
   - Num `needs parallel`, as outras tarefas rodam até o fim, também as que ainda não começaram e os `needs` delas. O motivo: a pessoa vê todas as falhas de uma vez, e a memória livre não muda o resultado.
   - Um `needs` sem `parallel` para na primeira falha, porque a linha de baixo conta com a de cima.
   - A tarefa que pediu não roda e aparece como `skipped`.
   - O código é o da primeira tarefa que falhou na ordem do arquivo, e não na do tempo, porque as mesmas falhas dão sempre o mesmo código.
   - Um erro da dale no meio de uma tarefa, como um arquivo que não existe, é uma falha dessa tarefa. Um `fail` e um `timeout` também.
   - Só um Ctrl-C, um sinal e um "não" a uma pergunta param tudo.
4. O plano numera as tarefas na ordem do arquivo.
5. Uma tarefa pedida não recebe o `@args` de quem a pediu.
6. Um `needs` não repassa um `param` sozinho. Se as duas tarefas têm um `param` com o mesmo nome, o da tarefa pedida tem um padrão e a chamada não o passa, o `--check` dá um aviso [warn-default], porque a pessoa pode achar que o valor passou. Passar qualquer valor, também o próprio padrão, tira o aviso.

**Recursos.** A dale decide sozinha quantas tarefas rodam, pela memória e pela CPU, e o arquivo não tem um limite para escrever. Ela só espera **antes** de começar uma tarefa. Nunca mata nem pausa uma por falta de recurso, porque ela pode ser um deploy pela metade. Sempre há pelo menos uma rodando. O algoritmo está em [Quantas tarefas ao mesmo tempo](arquitetura.md#4-quantas-tarefas-ao-mesmo-tempo).

### 3.5 Uma tarefa

1. Espere os `needs`.
2. Pegue o `lock`.
3. Espere os recursos. O tempo da tarefa começa aqui.
4. Rode os passos em ordem. Ao passar por um `on exit`, guarde-o. Ao passar por um `spawn`, inicie os programas e siga.
5. Se o último passo é `spawn` ou `wait`, fique até o Ctrl-C ou até um programa terminar.
6. A tarefa acaba no fim dos passos, no primeiro erro sem `on error`, num `fail`, num `timeout` ou num Ctrl-C.
7. Encerre os programas do `spawn`. Nenhum fica vivo depois da tarefa, porque uma porta ocupada quebra a rodada seguinte.
8. Rode os `on exit` guardados, do último para o primeiro.
9. Apague as pastas de `folder temporary`.
10. Solte a reserva e o `lock`, grave o histórico e escreva a linha de resultado.

`on exit` não muda o código da tarefa. Se a tarefa deu certo e a limpeza falha, vale o código da limpeza. Se um passo da limpeza falha, os outros `on exit` ainda rodam.

### 3.6 Um comando

1. Troque os valores. Um valor `nil` ou um nome sem valor já foi recusado antes.
2. Se a primeira palavra é uma função, vá para [3.7](#37-uma-função).
3. Confira a pasta do `in`. Se falta, a tarefa para, mesmo com `on error`.
4. Procure o programa. Se falta, `@exit_code` é 127 e vale o `on error`. Sem `on error`, a tarefa para [not-installed].
5. Inicie o programa com o ambiente de [3.9](#39-ambiente-e-path). Um programa sem teclado fica numa sessão própria; um com teclado fica no grupo da dale, para os dois receberem o Ctrl-C. Como iniciar e parar em cada sistema está em [Iniciar e parar programas](arquitetura.md#3-iniciar-e-parar-programas).
6. Ligue a entrada e as saídas:

| Forma | Entrada | Saída padrão | Saída de erro |
|---|---|---|---|
| `run` | teclado; vazia sem terminal | direto | direto |
| `run` com `stdin` | o texto, os bytes ou o cano | direto | direto |
| `run` com `stdout file` | teclado, ou `stdin` | o arquivo, em bytes | direto |
| `run` cujo bloco usa `@output` | teclado | guardada | direto |
| `nome = run` | teclado | guardada | direto |
| `quiet run` | vazia | escondida; toda, se falha | igual |
| `check` | vazia, ou `stdin` | a da última tentativa, se o tempo acaba | igual |
| `spawn`, tarefa em paralelo | vazia | na hora, com o nome na frente | igual |

7. Um programa sem teclado roda sem terminal, então um `sudo` escondido falha e não espera.
8. Se o `timeout` acaba, encerre o programa e o grupo dele. O `@exit_code` do `on error` é 124. É o número que o `timeout` do Linux usa.
9. Código 0: rode os outros passos do bloco. Outro código: rode o `on error`, e depois a tarefa **segue** na linha depois do bloco. Sem `on error`, a tarefa para. O padrão é parar, porque ele precisa ser o seguro. Seguir depois de um erro é uma escolha escrita. Se o `on error` só tem `print`, a linha de resultado conta a falha ([4.4](#44-a-tela)).

- Uma saída guardada, em `@output` ou em `nome = run`, vai até 16 MB. Acima disso, é erro [too-big], e o erro indica `stdout file`.
- `@output` é a saída padrão, sem a última quebra de linha. Vale no bloco e no `on error`, e é do comando do bloco mais próximo.
- `stdin` manda o valor sem nada no fim; uma lista vai com um item por linha. Se o programa fecha a entrada antes, não é erro. Uma função, `spawn` e `nome = run` não aceitam `stdin`. `stdin @pipe` entrega o que chegou à dale, veja [3.12](#312-o-que-chega-por-um-cano).
- `stdout file "x"` grava a saída padrão direto no arquivo, de qualquer tamanho e também se não é texto. As pastas que faltam são criadas antes de o programa começar, como em [2.9](#29-ações-que-mudam-algo). A dale grava num arquivo ao lado e troca o nome no fim, só se o programa deu certo. Se ele falha, o arquivo novo some e o antigo fica. Não vai junto com `@output`, `quiet`, `nome = run`, `check`, `spawn` nem uma função.
- Fechar por um sinal dá `stopped by signal N`, e o código é 128 + N. No Windows, vale o código do programa.
- **`check`:** repete o comando, a função ou o `request` ([3.15](#315-request-e-response)) até dar certo, com `interval` entre as tentativas (`1s` se falta). `timeout` conta tudo. No fim dele, encerre a tentativa e rode o `on error`, com o `@exit_code` da última. Sem `on error`, a tarefa para com 1. O `timeout` é obrigatório, porque um programa travado segura uma CI por horas. Se dá certo depois de falhar, uma linha diz quantas tentativas falharam e o motivo da última: `Ready after 6s, 6 tries failed before: curl localhost (exit code 7)`. Uma tentativa que falha pode já ter feito parte do trabalho. A saída de cada uma não aparece, porque esperar um servidor falha muitas vezes.

### 3.7 Uma função

1. A chamada é `run nome entrada=valor`. A mesma regra vale em `check`. Uma entrada que falta, sobra ou se repete é erro antes de rodar.
2. Os caminhos dela partem da raiz, e não do `in` de quem chamou. `in "web" run f` é erro se `f` é uma função.
3. O primeiro erro termina a função. Um `on error` na chamada cuida de todos os passos dela.
4. Se um caminho devolve um valor, todos terminam em `return` ou `fail`, com o mesmo tipo.
5. O `on exit` dela roda quando ela termina. Um `env` criado nela acaba com ela.
6. Uma função não chama a si mesma, nem por outra. Ela não tem `needs`, `confirm`, `help`, `lock`, `spawn` nem `wait`.

### 3.8 `lock`, `spawn` e pasta temporária

**`lock`.** Vale para todos os terminais e projetos do mesmo usuário. Se a dale morre, ele se solta sozinho, depois que o guardião encerra os programas dela. Uma dale aberta por uma tarefa com `lock` não espera: se ele está em uso, é erro. `--dry-run` e `--check` não o pegam. Ele fica na primeira linha da tarefa, porque muda quando ela começa.

**`spawn`.**

| O que acontece | Durante os passos | Na espera final |
|---|---|---|
| um programa termina com erro | a tarefa para na hora | os outros param, e a tarefa falha |
| um programa termina com 0 | a tarefa segue | os outros param, e a tarefa falha |
| Ctrl-C | a tarefa acaba | a tarefa acaba |

Se todos já terminaram com 0 antes da espera, é erro [no-program-running]. Depois de um Ctrl-C na espera, o código é 130.

**`folder temporary`.** Cria uma pasta vazia, única e só do usuário. Dentro de uma função, vive até o fim da tarefa que chamou. Num `for`, cada item cria uma. `--dry-run` não cria nada.

### 3.9 Ambiente e `PATH`

O ambiente de um programa é montado nesta ordem. O último ganha.

1. O ambiente da dale.
2. Os nomes declarados que estão num `--env-file`. Com dois arquivos, vale o último.
3. O padrão de cada `env NOME: tipo` ausente ou vazio. Um padrão `""` não cria a variável: ela sai do ambiente.
4. `env NOME = …` e `env PATH …` do topo.
5. As mudanças da tarefa até aquela linha, e as da função em curso.

- Uma variável vazia conta como ausente, porque numa CI um segredo sem cadastro chega vazio. Sem padrão, é erro antes de rodar.
- **Uma variável obrigatória do topo só para as tarefas que a usam,** porque ninguém precisa do banco para rodar o lint. Conta como uso o nome dela, com ou sem `${ }`, na tarefa, nas funções que ela chama, nas tarefas dos `needs` e num valor do topo que eles usam. Numa linha `env … =` do topo, conta para todas. Para as outras tarefas, a falta ou o valor de tipo errado não é erro, e o programa recebe a variável como ela está. Um script que lê a variável sem ela aparecer na tarefa pede o `env` dentro da tarefa.
- Uma função recebe o ambiente da tarefa nos programas dela, mas não lê esses nomes.
- Em `env PATH`, uma pasta relativa parte da raiz. O último `prepend` é procurado primeiro. Um valor vazio, ou com o separador do sistema, é erro. `remove` do que não está lá passa.
- `env NOME = …` aceita texto, nome, `run` e `file … read`. As outras ações de valor também valem. Uma conta não vale.
- A dale acrescenta a variável interna `DALE_TASK`, com o nome da tarefa que abriu o programa. Uma dale dentro de outra sabe por ela que não deve esperar recursos. A partir da 0.2, uma variável diz também qual `lock` a tarefa tem.

**Arquivo de `--env-file`**: uma linha é `NOME=valor`, vazia ou `#`. Aceita `export` na frente e aspas. `${ }` fica como texto, e um `#` depois do valor faz parte dele. O arquivo vai até 1 MB. Outra forma é erro, sem mostrar o conteúdo.

### 3.10 Ctrl-C

1. Os programas também recebem o Ctrl-C. Depois dele, nada novo começa: nem uma tarefa, nem um passo, nem um `on error`. Só os passos do `on exit` rodam.
2. Num `run` ligado ao teclado, a dale espera o programa acabar. Se ele termina com 0, a tarefa ainda para.
3. Nos outros, espera 5 s e encerra o programa e o grupo dele, como o terminal faz. Um programa que saiu do grupo não é da dale. Um serviço, como o do docker, é para o `on exit`.
4. Depois segue de [3.5](#35-uma-tarefa), passo 7. Nessa limpeza, a dale não pergunta e não apaga nada fora do projeto.
5. Os programas do `on exit` rodam sem teclado e não recebem o Ctrl-C, porque uma limpeza cortada deixa coisas para trás. Um Ctrl-C durante ela só mostra como forçar o fim: `On exit: running, press Ctrl-C three times quickly to stop it`.
6. Três Ctrl-C rápidos encerram tudo na hora, também a limpeza. O resultado diz `On exit: not run`, ou `On exit: stopped` se ela já tinha começado.
7. O código é 130.
8. `SIGTERM` e `SIGHUP` param a dale do mesmo jeito, com os códigos 143 e 129, porque um shell também dá 128 + o número do sinal. No Windows, o código é sempre 130, porque lá não há sinais. O resultado diz o que a parou: `by Ctrl-C`, `by SIGTERM` ou `by SIGHUP`, e no Windows `by Windows`, para uma janela fechada ou o fim da sessão.
9. Depois do primeiro sinal, cada escrita da dale tem 1 s. Se ninguém lê a saída, como em `dale | less` parado, a dale desiste dela, faz a limpeza e termina.

### 3.11 Código de saída

| Código | Quando |
|---|---|
| 0 | tudo deu certo |
| o do programa | um comando falhou e parou a tarefa. Com várias falhas, vale a regra de [3.4](#34-dependências-e-paralelo) |
| 1 | `fail`; resposta que não é sim; `timeout` de `run` ou `check`; `download` ou `request` que falhou; programa do `spawn` que terminou com 0 na espera; `--fmt --check` com arquivo fora do formato |
| 2 | erro da dale: arquivo inválido, chamada errada, chamada sem tarefa e sem terminal, ambiente, programa que falta antes de começar, arquivo que não existe, valor que não serve |
| 127 | um programa que falta, descoberto no meio da tarefa. É o número que o Bash usa |
| 128 + N | um sinal encerrou o programa, ou a dale: 143 é `SIGTERM` e 129 é `SIGHUP` |
| 130 | Ctrl-C |

Em `on exit`, `@exit_code` é este número. Em `on error`, é o do comando. No de um `download` ou `request` existe `@status` ([3.13](#313-pedidos-pela-rede)).

### 3.12 O que chega por um cano

`@pipe` é o que chega à dale por um cano ou por um arquivo do shell: `helm template my-app | dale apply` e `dale restore < backup.sql`. O arquivo diz qual tarefa espera uma entrada, então nada se perde nem é lido por acidente.

1. Ele vale em dois lugares, dentro de uma tarefa ou função. Em outro lugar é erro [pipe-needs-name].
   - `stdin @pipe`: o programa recebe a própria entrada da dale, de qualquer tamanho e também se não é texto. Nada passa pela memória.
   - `nome = @pipe` ou `nome: tipo = @pipe`: um texto em UTF-8, até 16 MB, sem a última quebra de linha. O nome vale em todo lugar, como outro valor.
2. O conteúdo só passa uma vez. Duas leituras no mesmo caminho de uma tarefa são erro no `--check` [pipe-twice], e dentro de `for` ou `check` também [pipe-repeats]. Duas tarefas da mesma chamada que leem são erro antes de rodar, também em `needs parallel`. Os dois lados de um `if` podem ler, porque só um roda.
3. Se a tarefa lê e nada vem (um terminal ou `/dev/null`), a chamada para antes do primeiro programa, com 2 [pipe-missing]. Se só um programa decide se a linha roda, o erro sai na linha. Um cano vazio é um texto vazio, e não um erro.
4. A dale nunca dá o cano a um programa sozinha. Sem `@pipe`, um `run` sem terminal tem a entrada vazia.
5. Se nenhuma tarefa da chamada lê e sobra conteúdo, a dale dá um aviso no fim [warn-pipe]. O código não muda. Ela olha uma vez, sem esperar e sem ler. Não há aviso quando:
   - o git chamou a dale (existe `GIT_PREFIX` ou `GIT_DIR`), porque ele sempre escreve na entrada de alguns hooks, como `pre-push`;
   - um arquivo já foi lido em parte, como num laço `while read … done < lista`, porque ele é de outro programa. Num laço com um cano, quem escreve usa `dale lint < /dev/null`.
6. `--dry-run` e `--check` nunca leem o cano.

### 3.13 Pedidos pela rede

`download` (0.2) guarda um arquivo. `request` (0.3) fala com uma API, e `response` (0.3) lê a resposta. A dale faz o pedido sem outro programa, porque nem todo sistema tem `curl` ou `wget`. O `debian:stable-slim` não tem nenhum dos dois.

```dale
answer = request GET "https://registry.npmjs.org/my-app/${release}" {
  header {
    Accept = "application/json"
  }
  retry 3
}
code = response answer status
```

O que só vale para um deles está em [3.14](#314-download) e [3.15](#315-request-e-response).

**Quando uma falha para a tarefa.** Uma falha de rede é não ter a resposta inteira: servidor não achado, certificado recusado, conexão caída, também no meio da resposta, ou `timeout`.

| Forma | Falha de rede | Código fora de 200 a 299 |
|---|---|---|
| `request` | para | para, porque ninguém lê o código |
| `request` com `on error` | roda o bloco, e a tarefa segue | roda o bloco, e a tarefa segue |
| `nome = request` | para, porque o nome fica sem valor. Não aceita `on error`, como `nome = run` | não para. Um 404 ou um 500 é uma resposta, e a pessoa decide com `response nome status` |
| `check request` | tenta de novo até o `timeout` | tenta de novo até o `timeout` |
| `download` | para, e não grava nada | para, e não grava nada, porque uma página de erro não é o arquivo |
| `download` com `on error` | roda o bloco, e a tarefa segue. Não grava nada | igual |

1. Depois do `on error`, a tarefa segue na linha depois do bloco, como em [3.6](#36-um-comando). Um `fail` no bloco a para.
2. O `on error` cuida também de um `sha256` errado. Ele não cuida de um erro da dale: um endereço ou um cabeçalho inválido, um arquivo de `body file` que falta, um destino que não aceita o arquivo. Nesses casos, a tarefa para.
3. **`@status`** (0.2) é um `number`: o código da última resposta. É 0 se não houve a resposta inteira. Só existe dentro do `on error` de um `download` ou de um `request`, também com `check`, e é do bloco mais próximo. Em outro lugar é erro [not-here]. Com um `sha256` errado, ele é o código que veio, como 200.
4. Nesse `on error` não existem `@output` nem `@exit_code`, porque nenhum programa rodou. O `@exit_code` do `on error` de uma função é 1, se foi um pedido que falhou nela.
5. Um pedido que para a tarefa sai com 1. Um erro da dale sai com 2.

**O bloco.** As linhas vêm nesta ordem, e cada uma aparece no máximo uma vez. Nenhum passo cabe no bloco fora do `on error`, porque os passos seguintes ficam depois dele.

| Linha | `download` | `request` | `nome = request` | `check request` |
|---|---|---|---|---|
| `method` | sim | não, porque o método vem depois da palavra | não | não |
| `query`, `header`, `body` | sim | sim | sim | sim |
| `sha256`, `executable` | sim | não, porque nenhum arquivo é gravado | não | não |
| `retry` | sim | sim | sim | não, porque o `check` já repete toda falha |
| `interval` | não | não | não | sim. `1s` se falta |
| `timeout` | sim | sim | sim | obrigatório |
| `on error` | sim | sim | não | sim |

**Métodos.** A lista é fechada, e vem do [registro da IANA](https://www.iana.org/assignments/http-methods/methods.csv). `GET`, `HEAD`, `OPTIONS`, `TRACE` e `QUERY` leem. `POST`, `PUT`, `PATCH` e `DELETE` enviam.

1. Outro método, ou um em minúsculas, é erro antes de rodar, com o certo no `Next`. `CONNECT` e os do WebDAV ficam fora, porque servem a proxies e a pastas remotas.
2. `body` com `GET`, `HEAD` ou `TRACE` é erro antes de rodar, porque o HTTP não dá sentido a ele. Com os outros métodos, `body` é opcional.
3. `TRACE` com um segredo num cabeçalho é erro antes de rodar, porque o servidor devolve no corpo tudo o que recebeu.

**Endereço.**

1. Ele começa com `http://` ou `https://` e tem um servidor. Um endereço errado é erro, antes de rodar se já é conhecido.
2. O texto do endereço vai como está, também um valor dentro dele. A dale não codifica nada ali, porque não sabe se uma `/` ou um `?` do valor é de propósito. Um espaço ou um sinal de controle é erro, e um espaço se escreve `%20`.
   - Para um valor depois do `?`, use `query { }`, que codifica.
   - Para um valor no caminho, não há uma forma que codifique. Uma `/`, um `?` ou um `#` dele muda o endereço.
3. Um `usuário:senha@` antes do servidor vai no cabeçalho `Authorization`, na forma Basic, e nunca aparece na tela. Junto com um `Authorization` no bloco, é erro.
4. O que vem depois de `#` não é enviado.
5. O certificado de `https://` é sempre conferido, e nada desliga isso.

**Campos do endereço.** `query { }` põe campos depois do `?`, na ordem do arquivo, com qualquer método.

```dale
answer = request GET "https://api.example.com/search" {
  query {
    name = name
    page = 2
  }
}
```

1. A dale codifica cada nome e cada valor, em UTF-8. Só letras sem acento, números, `-`, `.`, `_` e `~` ficam como estão. Um espaço vira `%20`, e não `+`, porque `+` só é um espaço num formulário. Um `%` também é codificado, então o valor se escreve sem codificar.
2. Se o endereço já tem `?`, os campos vêm depois do que ele tem, e nada dele muda, também com um nome igual. Os campos ficam antes do `#`.
3. Os campos seguem as regras de `body form { }`: uma lista, um `nil` e um campo dentro de campo são erro, o mesmo nome pode se repetir, um nome com outros sinais vai entre aspas, e `yes` vai como `yes`.
4. Um redirecionamento usa o endereço que o servidor deu. A dale não põe os campos nele.

**Cabeçalhos.**

1. O nome vai sem aspas, com os sinais que o HTTP aceita. `#` e `'` ficam fora, porque já têm um sentido na dale. Outro sinal é erro antes de rodar.
2. O valor vira texto, como em `${ }`. Uma lista e `nil` são erro. Uma quebra de linha ou outro sinal de controle no valor é erro, porque criaria outro cabeçalho.
3. O mesmo nome duas vezes é erro antes de rodar, também com outras maiúsculas, porque para o HTTP é o mesmo cabeçalho.
4. Maiúsculas não são erro. O `--fmt` escreve em maiúscula a primeira letra de cada parte e não muda as outras: `content-type` vira `Content-Type`, e `DD-API-KEY` fica igual.
5. `Content-Length`, `Transfer-Encoding` e `Connection` são erro, porque a dale os calcula. Num `download`, `Range` e `If-Range` também são.
6. A dale envia `User-Agent: dale/VERSÃO`, porque algumas APIs recusam um pedido sem ele. O do bloco ganha.
7. Os mesmos cabeçalhos em vários pedidos ficam numa função que faz o pedido. Não há uma palavra para os dividir.

**Corpo.** A dale escreve o `Content-Type`. Se `header` tem um, vale o dele.

| Forma | O que envia | `Content-Type` |
|---|---|---|
| `body json { }` | o JSON, com as regras de `json { }` em [2.10](#210-json) | `application/json` |
| `body form { }` | os campos de um formulário, na ordem do arquivo. Os sinais de cada nome e valor são codificados | `application/x-www-form-urlencoded` |
| `body file "x"` | os bytes do arquivo, de qualquer tamanho, sem passar pela memória | `application/octet-stream`. A dale não adivinha pelo nome do arquivo |
| `body VALOR` | um valor que já existe. Uma lista e `nil` são erro | `application/json` se o tipo é `json`. Senão, `text/plain; charset=utf-8` |

1. Um formulário não tem campo dentro de campo, nem lista, nem `nil`. O mesmo campo pode se repetir, porque é assim que um formulário envia vários valores. Um nome com outros sinais vai entre aspas: `"items[0][price]" = price`.
2. Num formulário, `yes` vai como `yes`. Se a API espera `true`, escreva `"true"`.
3. O caminho de `body file` parte da raiz. O arquivo é lido de novo em cada tentativa.
4. `body json { }` e um valor do tipo `json` chegam na 0.3, também em `download`, porque o JSON chega nela. As outras formas chegam com o `download`, na 0.2.

**`retry`.** Nada tenta de novo sozinho. A pessoa escreve `retry 3`, que são mais 3 tentativas depois da primeira. Vale para qualquer método. O número é escrito no arquivo, e `retry 0` é erro.

| O que aconteceu | Tenta de novo |
|---|---|
| servidor não achado, conexão recusada ou caída, 30 s sem receber nada | sim |
| 429, 502, 503, 504 | sim |
| outro código, como 401, 403, 404 e 500 | não, porque quase nunca passa sozinho. `check request` repete |
| certificado recusado, `sha256` errado | não, porque pode ser um ataque ou o arquivo errado |

1. A espera é de 1 s, e dobra a cada tentativa até 30 s. Se a resposta tem `Retry-After`, vale ele. Cada nova tentativa aparece na tela.
2. Um `Retry-After` com mais de 5 min encerra as tentativas, se não há `timeout`, porque um servidor não pode prender a tarefa. O erro diz quanto ele pediu.
3. Quando as tentativas acabam, vale o último resultado. Em `nome = request`, um 503 na última tentativa é a resposta.
4. Sem `retry`, o erro de uma conexão caída sugere `retry 3`. Num método que envia, ele não sugere. Ele diz que o servidor pode ter recebido o pedido, porque repetir pode cobrar duas vezes.

**`timeout`.** Conta tudo junto: as tentativas, as esperas e os redirecionamentos.

1. Sem ele, 30 s sem receber nada contam como conexão caída.
2. Com ele, só ele conta até o primeiro byte da resposta, porque uma API pode demorar para fazer um relatório. Depois do primeiro byte, os 30 s contam também, porque `retry 5` com `timeout 30m` não pode gastar os 30 min numa conexão morta.
3. Se a próxima espera não cabe no tempo que falta, a dale não espera, e vale o último resultado.
4. Num `check request`, os 30 s valem sempre, também antes do primeiro byte, para uma conexão parada não gastar o tempo todo.

**Redirecionamento.** A dale segue 301, 302, 303, 307 e 308, até 10 vezes. O código que conta é o da última resposta.

1. Um 303 vira `GET`, sem o corpo, a não ser num `HEAD`. Um 301 ou 302 de um `POST` também vira `GET`. Nos outros casos, o método e o corpo ficam, como num navegador.
2. **Numa troca de servidor,** a dale não envia um cabeçalho com um segredo no valor. Também nunca envia `Authorization`, `Cookie` nem o `usuário:senha@`, com segredo ou não. Trocar de servidor é mudar o nome, a porta, ou entre `http` e `https`. O que saiu não volta nos redirecionamentos seguintes.
3. A dale não segue de `https://` para `http://`, nem leva um corpo com um segredo a outro servidor. Também não segue depois de 10 vezes. Nesses casos, a resposta é a do próprio redirecionamento, como 302, e a causa do erro diz o motivo.

**Segredos.** Valem as regras de [2.5](#25-secret).

1. Um endereço que é um segredo aparece como `${SLACK_WEBHOOK}`. Num corpo que aparece na tela, o valor de um segredo vira `***`.
2. A resposta não é um segredo por causa do que foi enviado, como a saída de um programa. Se ela traz um, guarde num nome que é `secret`: `token: secret = response answer text`.
3. A dale nunca mostra os cabeçalhos, nem os enviados nem os recebidos.

**Na tela.** As linhas vão para a saída de erro.

| Momento | O que aparece |
|---|---|
| `request` que deu certo | uma linha com o método, o endereço, o código e o tempo: `POST api.github.com/repos/acme/app/deployments/42/statuses   201, 0.4s`. Nunca o corpo, porque ele pode ser grande ou ter um token |
| `nome = request` que teve resposta | nenhuma linha, porque a tarefa lê a resposta |
| nova tentativa | `GET api.example.com/status answered 503, trying again in 1s (try 2 of 4)` |
| `check request` | o mesmo de um `check`: `Ready after 6s, 6 tries failed before: GET localhost:3000/health (no answer)`. Se o tempo acaba, a última resposta |
| `download` em andamento | o nome do arquivo e o tamanho: `kubectl   32 MB of 58 MB`. Sem o total, só o que já veio |
| `download` com a conexão caída | `dataset.zip   48 MB of 120 MB, connection lost, trying again in 1s (try 2 of 6)`, e depois `continuing from 48 MB` ou `the server cannot continue, starting again` |
| `download` pronto | `dataset.zip   120 MB, done`, ou `node.tar.gz   already here, sha256 is right` |
| falha | o método, o endereço e o código, e também o corpo, porque é nele que a API diz o motivo |

1. O endereço aparece sem `https://` numa linha e inteiro num erro. O que vem depois de `?`, também os campos de `query { }`, aparece como `?…`, porque muitas APIs põem ali uma chave. De um redirecionamento, só aparece o nome do servidor.
2. O corpo de uma falha aparece também com `on error`, porque o bloco não consegue ler o corpo. Só os primeiros 4 KB aparecem, sem códigos de controle. Se ele não é texto, aparece só o tamanho.
3. Uma falha cujo `on error` só tem `print` entra na linha de resultado ([4.4](#44-a-tela)): `1 failure ignored: POST ${SLACK_WEBHOOK} (answered 500)`, ou `(no answer)`. O aviso [warn-only-prints] também vale.

**Antes de rodar.** O `--dry-run` não envia nada. Ele mostra o pedido entre os passos da tarefa, como num `run` ([4.2](#42-opções)), e o endereço esconde o mesmo que na tela. O `--check` também não envia nada, e não confere se o servidor existe.

**Ctrl-C.** O pedido para na hora, e o arquivo pela metade some. O servidor pode já ter recebido um envio. Um pedido num `on exit` roda até o fim, como os programas dele ([3.10](#310-ctrl-c)).

### 3.14 `download`

`download "URL" to "CAMINHO"` grava os bytes da resposta num arquivo, de qualquer tamanho e sem passar pela memória. As regras comuns estão em [3.13](#313-pedidos-pela-rede).

```dale
download "https://dl.k8s.io/release/${latest}/bin/linux/amd64/kubectl" to "bin/kubectl" {
  sha256 sum
  executable
  retry 3
  timeout 5m
}
```

1. **Método.** Sem `method`, é `GET`. Um arquivo que só um envio devolve pede `method POST` e, se preciso, `body`. `method HEAD` é erro antes de rodar, porque a resposta dele nunca tem um arquivo.
2. **Destino.** É o caminho completo, com o nome do arquivo, como em `copy to`. Um caminho que termina em `/` é erro antes de rodar. Uma pasta com esse nome é erro [is-folder]. Valem as regras de caminho de [2.9](#29-ações-que-mudam-algo).
3. **O arquivo antigo.** Um arquivo que já existe é trocado, ao contrário de `copy to`, porque baixar de novo é atualizar. A dale grava num arquivo ao lado e troca o nome só no fim, se tudo chegou e o `sha256` está certo. Numa falha, o arquivo ao lado some e o antigo fica. Um link e as permissões do antigo ficam, como em `stdout file`.
4. **Pastas que faltam.** São criadas, com a linha de [2.9](#29-ações-que-mudam-algo). A dale as cria só depois de um código de 200 a 299, para um 404 não deixar uma pasta nova.
5. **`sha256`** recebe um texto com 64 algarismos hexadecimais. Maiúsculas e espaços em volta não contam. Outro texto é erro, antes de rodar se já é conhecido. Senão, antes do pedido.
6. **Já está aqui.** Se o arquivo existe e o `sha256` dele é o do bloco, a dale não faz o pedido, com qualquer método. Sem `sha256`, ela baixa sempre, porque não sabe se o arquivo mudou.
7. **`executable`** dá a permissão de rodar no macOS e no Linux a quem pode ler o arquivo. Vale também quando ele já estava aqui. No Windows não faz nada, porque lá vale o `.exe` do nome.
8. **Continuar de onde parou.** Com `retry`, a tentativa seguinte pede só o que falta, com `Range` e `If-Range`.
   - Só vale com `GET` e dentro do mesmo `download`. Cada tentativa parte do endereço escrito, porque o de um redirecionamento pode ter vencido.
   - A dale recomeça do zero se o servidor não sabe continuar, se o arquivo mudou lá, ou se a resposta não tem uma marca para comparar (`ETag` forte ou `Last-Modified`). Juntar duas versões estraga o arquivo.
   - Uma resposta com menos bytes do que o servidor anunciou é uma conexão caída.
9. **`http://`** sem `sha256` dá um aviso, e não um erro, porque muitas empresas têm um servidor interno só com `http`. O aviso diz que alguém na rede pode trocar o arquivo, e o `Next` sugere `https` ou `sha256`.
   - Não há aviso para `localhost`, `127.0.0.1` e `[::1]`.
   - O `--check` dá o aviso se o texto do endereço começa com `http://`. Se só um valor da tarefa diz isso, o aviso sai na hora, antes do pedido.
10. `check download` não existe. Para esperar um arquivo, use `check request HEAD` antes do `download`.

### 3.15 `request` e `response`

O método é sempre escrito: `request POST "URL"`. Um `request` aceita `http://` sem aviso. Ele não grava um arquivo: para isso existe `download`. As regras comuns estão em [3.13](#313-pedidos-pela-rede).

**`check request`** repete o pedido até um código de 200 a 299, também um envio, porque a pessoa escreveu `check`. Ele repete toda falha de rede e todo outro código, também um 404. A espera é sempre o `interval`, também se a resposta tem `Retry-After`. Um erro da dale para na hora. As outras regras são as do `check` em [3.6](#36-um-comando). No `on error`, `@status` é o da última tentativa.

**A resposta.** `nome = request` guarda uma resposta, e só `response` a lê.

1. Uma resposta não é um texto e não tem um tipo que se escreve. `${answer}` é erro, com `response answer text` no `Next`. `json answer get` também é, com `response answer json`.
2. Ela não vai a um `print`, um `param`, uma lista, um `json { }`, um `return`, um `env` nem uma comparação. Uma função devolve o que leu dela.
3. `answer: text = request …` e `env NOME = request …` são erro, pelo mesmo motivo.
4. Uma resposta que nenhum `response` lê é erro [never-used], como todo valor ([2.2](#22-escopo)). Para não ler nada, escreva `request` sem nome.
5. O corpo fica na memória, até 16 MB depois de descomprimido. Acima disso, é erro [too-big], e o erro indica `download`.

| Forma | Tipo | Regras |
|---|---|---|
| `response NOME status` | `number` | o código da resposta, como 200 |
| `response NOME json` | `json` | o corpo, conferido como em [2.10](#210-json). Um corpo vazio ou que não é JSON é erro [not-json] |
| `response NOME text` | `text` | o corpo, sem a última quebra de linha, como em `file … read`. Um corpo vazio dá `""`. Um que não é UTF-8 é erro [not-utf8] |
| `response NOME header "X"` | `text` | maiúsculas no nome não contam. Se veio mais de uma vez, os valores se juntam com vírgula e espaço. Um que falta é erro, a não ser com `default`. Um vazio não falta |

1. `response` lê o corpo de qualquer código, também de um 404. Quem precisa de um 200 pergunta o `status` antes.
2. `default` só vale em `header`, porque o resto existe em toda resposta. Ele aceita um valor ou `nil`, como em `json … get`.
3. O nome é só o de uma resposta. Outro valor é erro antes de rodar.
4. O que um `response` dá precisa de uso, como em toda ação: uma linha só com `response answer status` é erro [result-unused].
5. Numa pergunta, `response` vale à esquerda, como as outras ações: `if response answer status is 404`. Com `default`, ele pede um nome antes.

## 4. O comando `dale`

### 4.1 Forma

```text
dale [--help] [--version]
dale TASK --help
dale --check [--env-file=PATH]...
dale --fmt [--check]
dale TASK [--name=value]... [--dry-run] [--confirm] [--plain] [--env-file=PATH]... [-- WORDS]
```

1. A tarefa vem primeiro. Depois dela a ordem é livre, até `--`.
2. O valor começa depois do primeiro `=`. `--name value` é erro. `param web_port` no arquivo é só `--web-port` na chamada, porque `-` é a forma comum de uma opção, e `_`, a de um nome num arquivo. `--web_port` é erro que sugere `--web-port`.
3. Uma lista repete a opção. Repetir outro `param` é erro. Uma lista sem padrão pede um item ou mais.
4. `--name=` só vale em `text`.
5. `--` numa tarefa que não usa `@args` é erro.
6. O caminho de `--env-file` parte da pasta em que a pessoa está.
7. Se a tarefa tem um `param` do tipo `secret`, um erro da chamada nunca mostra um valor digitado, porque qualquer palavra pode ser o segredo. Ele diz a opção ou o lugar da palavra.
8. O `Next` que repete a chamada dá exatamente os mesmos valores, no Windows também no `cmd` e no PowerShell. Se um valor não cabe com segurança em uma linha, ou é segredo, o `Next` não traz um comando: ele diz para repetir a mesma chamada e qual valor dar de novo. Um comando sem o valor usaria o padrão do `param`, e seria outra execução sem nenhum erro.
9. A dale segue um `tasks.dale` que é um link. Se ele sai do projeto e a primeira linha do arquivo não é dale, o erro diz qual é o arquivo e não mostra o conteúdo, porque ele pode ser privado.

### 4.2 Opções

| Opção | O que faz |
|---|---|
| `--help` | mostra as tarefas e a frase de cada `help`, e sai com 0. Sem um `tasks.dale`, mostra as opções e como começar, e também sai com 0, porque a pessoa pediu ajuda e a recebeu. Um arquivo com erro mostra os erros e sai com 2 |
| `TASK --help` | mostra só a tarefa: a frase do `help`, cada `param` com o que aceita e o padrão, as tarefas do `needs` e como rodar. Não roda nada e sai com 0. As regras estão abaixo |
| nada | mostra o mesmo que `--help`. Sem um `tasks.dale`, também para com [no-file] e sai com 2. Sem terminal, com a mesma regra da pergunta ([3.2](#32-a-pergunta)), ele mostra a lista, para com [nothing-ran] e sai com 2, porque nada rodou e um pipeline não pode passar |
| `--version` | mostra a versão da dale. Só vale sozinha |
| `--check` | confere o arquivo inteiro e procura todos os programas. Um erro sai com 2, e só avisos, com 0 |
| `--fmt` | grava o formato padrão nos arquivos do projeto e mostra os que mudaram |
| `--fmt --check` | não muda nada, mostra os que mudariam e sai com 1 |
| `--dry-run` | mostra o plano com os valores, as perguntas e os passos de cada tarefa. Não inicia, muda nem pergunta nada. As regras estão abaixo |
| `--confirm` | aprova a chamada inteira. Não leva valor |
| `--env-file=PATH` | lê variáveis. Só entram os nomes declarados |
| `--plain` | desliga cor e animação |

**A ajuda de uma tarefa:**

1. `dale --help TASK` é o mesmo que `dale TASK --help`.
2. O `--help` ganha dos outros parâmetros e opções da chamada, e a dale não os confere, porque quem pede ajuda pode ter errado a chamada. O nome de uma segunda tarefa continua sendo erro.
3. Uma tarefa que não existe, uma função e um arquivo com erro dão o mesmo erro que numa chamada. Sem um `tasks.dale`, o erro é [no-file].
4. Depois de `--`, o `--help` vai para o programa.
5. O padrão aparece como o arquivo escreve, porque a ajuda não lê o ambiente. O padrão de um `secret` nunca aparece.
6. Só aparecem as tarefas que ela mesma pede com `needs`. O `--dry-run` mostra todas, em ordem.

**Os passos no `--dry-run`:**

1. Um valor conhecido antes de rodar aparece pronto: um `param`, uma constante, uma variável do ambiente e uma conta com eles. Um valor que só a execução dá fica com o nome, `${app_version}`. A linha que dá esse valor aparece, para explicar o nome. Um `env NOME = …` de uma tarefa ou função aparece sempre, porque muda os programas. As duas ficam fora se o nome é um `secret`. A dale não lê um arquivo para saber um valor.
2. Um `secret` aparece como `${nome}`, também dentro de um texto maior. Um texto ou número que o arquivo compara com um segredo vira `***`, como em `if pw is ***`, porque ele pode ser o segredo.
3. Um `if` com a resposta conhecida mostra só os passos que rodam. Num `and` ou `or`, basta a parte que decide. Sem a resposta, aparecem a pergunta como o arquivo a escreve, os passos e o `else`.
4. Um `for` mostra a lista e os passos uma vez, com o nome do item, porque a lista pode ser longa. Uma lista conhecida e vazia não mostra nada.
5. Uma função mostra a chamada e os passos dela. Depois de 20 mil passos, cada função só aparece mais uma vez, porque funções que chamam outras duas vezes dobram o texto.
6. `check` mostra o `timeout`, e um comando, o `stdin`. `in`, `on error` e `on exit` mostram os passos deles. Um `on error` sem nada para mostrar, como um que só tem `print`, vira `continues if it fails` no comando.
7. `print`, `quiet` e o `timeout` de um `run` não aparecem, porque não dizem o que muda. Um passo depois de um `fail` ou `return` certo também não.
8. **`At the same time`** junta as tarefas que o plano deixa rodar ao mesmo tempo. Ele vem da ordem dos `needs`, e não da memória livre. Dentro dele, `after 3` diz que a tarefa espera a 3. Uma tarefa que dois lugares pedem começa no primeiro pedido, então só conta a espera que vale para todos.

**Formato do `--fmt`:** UTF-8, LF, uma quebra no fim, nenhum espaço no fim da linha, dois espaços por nível e 80 colunas. Um comando longo ganha uma opção por linha, com `\`. Um texto e uma condição não se quebram. Nenhum nome novo aparece.

### 4.3 Saídas

- Saída padrão: `print` e a saída padrão dos programas.
- Saída de erro: tudo o que a dale escreve e a saída de erro dos programas.
- `print` de uma lista escreve um item por linha. Nada vem na frente do item, porque outro programa pode ler a saída.

### 4.4 A tela

O que aparece em cada momento, e como, está em [A tela](arquitetura.md#5-a-tela). **O texto exato de cada saída,** como a lista do `--help`, o plano do `--dry-run`, a pergunta e a linha de cada aprovação do `--confirm`, é o das páginas [`command`](../website/src/content/docs/pt-br/reference/command.mdx) e [`confirm`](../website/src/content/docs/pt-br/reference/confirm.mdx) do website, porque os exemplos do website são testes da ferramenta. Quatro regras valem para quem lê a saída com um programa:

1. **Texto simples,** sem cor nem animação: com `--plain`, com `CI`, com `TERM=dumb`, com `TERM` vazio (menos no Windows) ou quando a saída de erro não é um terminal.
2. **Linha de resultado:** tarefa, parâmetros com o nome do arquivo, `done` ou `failed`, tempo, como `deploy env=production   done   12s`. Um texto com espaço vai entre aspas, uma lista repete o nome, e um `secret` mostra `${nome}`. Uma falha cujo `on error` só tem `print` aparece depois do `done`: `deploy   done, 1 failure ignored: npm test (exit code 1)   12s`. Com várias, a linha dá o número e as duas primeiras. É a mesma regra do aviso [warn-only-prints] do `--check`, porque outro passo no bloco cuida da falha. O código continua 0, e não há aviso na hora, porque o programa já mostrou o erro.
   - **Um passo pulado também aparece,** porque um deploy que não saiu parece um que deu certo: `release   done, 1 step skipped: GITHUB_REF is "refs/heads/main", not "main"   3s`. Com vários, a linha dá o número e o primeiro motivo: `2 steps skipped, first: …`.
   - Conta cada vez que um `if` sem `else` dá "não", com um `run`, `check`, `spawn`, `download`, `request` ou uma mudança de arquivo no bloco. Um bloco que termina em `fail`, `skip` ou `return` não conta.
   - Só conta se o "não" vem de um `nome is valor`, em que o valor não é um texto vazio. Num `and`, vale a parte que decidiu; num `or`, a primeira desse tipo. As outras perguntas, como `is not ""`, `exists` e `contains`, quase sempre perguntam se há trabalho a fazer.
   - Não conta um nome do tipo `yes or no` ou de escolha, como `@system`, porque a pessoa ou o computador já escolheu. Também não conta um `if` dentro de `on error` ou `on exit`, que pergunta o que aconteceu.
   - Um valor longo aparece cortado, sempre depois de esconder os segredos, porque um pedaço de um segredo não seria reconhecido.
3. **As falhas em paralelo vêm no fim,** antes da lista de tarefas, uma depois da outra e na ordem do arquivo.
   - Cada uma tem o título `Output of npx, from lint`, a saída do programa que falhou e o erro. Sem saída, o título é `From lint`.
   - De uma saída longa, só vêm as últimas 50 linhas, porque ela já apareceu inteira na hora. A de um `quiet` aparece inteira quando ele falha, se passa de 50 linhas.
   - Uma falha que um `on error` trata não vem no fim.
   - No texto simples, também no GitHub Actions, uma linha diz a falha na hora, se outras tarefas ainda rodam ou vão começar: `lint failed, the other tasks continue`. Sem ela, uma CI fica em silêncio até o fim. A linha viva já mostra a falha.
4. **Avisos do arquivo:** se as tarefas da chamada têm avisos, a dale diz quantos em uma linha, uma vez: `1 warning in the tasks of this call. To see it, run "dale --check"`. O texto de cada aviso só aparece no `--check`.
   - A linha vem antes da pergunta do `confirm`, porque é ali que a pessoa decide. O `--dry-run` também a mostra. Ela não para a chamada nem muda o código.
   - Contam os avisos das tarefas da chamada, das que elas pedem com `needs`, das funções delas e das linhas do topo que elas usam.
   - Não contam os avisos que dependem do computador, como [warn-program], porque procurar programas deixa lenta uma chamada pequena, e a pessoa nem sempre pode resolver a falta.

### 4.5 Variáveis que a dale lê

| Variável | Efeito |
|---|---|
| `NO_COLOR` | sem cor |
| `CI`, `TERM` | texto simples, como em [4.4](#44-a-tela) |
| `LC_ALL`, `LC_CTYPE`, `LANG` | a primeira que não está vazia diz se o terminal usa UTF-8. Se não usa, ou se todas estão vazias, os símbolos viram ASCII. O Windows não lê nenhuma |
| `GITHUB_ACTIONS=true` | grupos na saída em paralelo |
| `GIT_PREFIX`, `GIT_DIR` | nenhum aviso sobre o cano ([3.12](#312-o-que-chega-por-um-cano)) |
| `DALE_RESOURCES=off` | não espera memória nem CPU, com uma tarefa por núcleo no máximo. O `lock` continua. Outro valor é erro |
| `HOME`, `USERPROFILE`, `TMPDIR`, `TMP`, `TEMP`, `XDG_CACHE_HOME`, `LOCALAPPDATA` | `@home`, `@system_temp` e `@system_cache` |
| `PATH`, `PATHEXT` | procurar programas |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`, também em minúsculas | o proxy de `download` e `request`, porque numa empresa a rede muitas vezes só passa por ele. Vale o ambiente da tarefa ([3.9](#39-ambiente-e-path)) |

### 4.6 Valores prontos do sistema

| Valor | Conteúdo |
|---|---|
| `@root`, `@home`, `@system_temp`, `@system_cache` | caminho completo, com `/` e sem `/` no fim |
| `@system` | `macos`, `linux`, `windows` |
| `@system_arch` | `amd64`, `arm64`, `x86`, `armv5`, `armv6`, `armv7`, `riscv64`, `loong64`, `ppc64`, `ppc64le`, `s390x`, `mips`, `mipsle`, `mips64`, `mips64le`. É a da máquina, e a de 32 bits num sistema de 32 bits |
| `@system_name` | o `ID` do Linux, ou `linux`; `macos`; `windows` |
| `@system_version` | `version`: o `VERSION_ID`, a do macOS ou a do Windows. `nil` se não existe |

### 4.7 Efeitos e MCP

Os efeitos saem da árvore do arquivo, sem rodar nada. Eles somam os dois lados de cada `if` e tudo o que a tarefa alcança por `needs`, funções e `on exit`.

```json
{
  "task": "clean", "line": 12, "needs": [], "params": {}, "confirm": false,
  "effects": {
    "reads": [], "writes": [], "reads_env": [],
    "deletes": [{"path": "dist", "task": "clean", "line": 13}],
    "runs": [{"command": "docker image prune --force", "task": "clean", "line": 14}],
    "requests": [], "unknown": ["docker"]
  }
}
```

- `confirm` é `true` se a tarefa pode perguntar. Um caminho fora do projeto leva `"outside_project": true`. Um caminho calculado aparece como modelo: `backups/${m}.dump`.
- `requests` lista cada `download` e `request`, com método, endereço, tarefa e linha: `{"method": "POST", "address": "https://api.example.com/reports", "task": "report", "line": 9}`. O endereço esconde o mesmo que na tela ([3.13](#313-pedidos-pela-rede)). O destino de um `download` entra em `writes`, e um `body file`, em `reads`.
- `unknown` lista os programas de `runs`, porque a dale não sabe o que eles fazem.
- O MCP só consulta: tarefas, efeitos, `--dry-run` e `--check`. Ele nunca executa.

## 5. Erros e avisos

### 5.1 Forma

```text
tasks.dale:4:17  error: imge does not exist

  run docker push ${imge}
                  ^^^^^^^
  Cause: …
  did you mean: image
```

1. Um erro da chamada não tem lugar: `error: …`.
2. `Cause:`, `Next:` e `did you mean:` só aparecem se acrescentam algo. `Next:` diz o próximo passo quando não há um nome para sugerir. A sugestão por parecido usa o nome mais próximo. Uma sugestão só usa o que a versão em uso tem, porque a pessoa vai escrever o que leu. **Todo erro ajuda uma pessoa e uma IA a dar o próximo passo certo.**
3. A coluna é a do pedaço errado. Em `nome = …`, é a do valor. Num erro de JSON, é a da palavra `json`.
4. **Comando que falha:** uma linha só. Numa função, com `${ }` no comando ou no `in`, a forma longa: a linha do comando, uma linha por chamada (a mais próxima primeiro), os valores usados e a pasta.
5. Na forma longa, um texto vai entre aspas, uma opção e um número vão sem, e uma lista vai como `["a", "b"]`.
6. O `id` não aparece na tela. Ele serve para o código e os testes.
7. **A falta de uma pessoa** tem uma linha própria, `Question`, e o `Next` dela passa pela pessoa. Com várias perguntas, há uma `Question` para cada uma: `Question of migrate: Changes the database`.

```text
error: publish needs a person to confirm it
  Cause: there is no terminal to ask
  Question: Updates the live site
  Next: show the person "dale publish --dry-run".
        If they agree, run "dale publish --confirm"
```

### 5.2 Tabela

O texto, a causa, a sugestão e o código de cada erro e aviso estão em [table.go](../internal/diagnostic/table.go). O `id` de cada um está em [id.go](../internal/diagnostic/id.go), em grupos por assunto. Se a causa depende do caso, quem dá o erro a escolhe.

## 6. Uma palavra usada antes da versão dela

1. O parser lê a linguagem inteira desde a 0.1, menos `download`, `request` e `response`. Deles, ele só diz a versão, e pula a linha com o bloco dela, para dar um erro só. Uma tabela única no código diz a versão de cada forma, com os mesmos dados de [versions.mjs](../website/src/versions.mjs).
2. Uma forma de uma versão que ainda não chegou é erro [too-early], com linha e coluna. É a **forma** que conta, como `x = json …`. A palavra já é reservada desde a 0.1, porque assim uma versão nova nunca quebra um arquivo.
3. Um valor pronto que ainda não chegou também é erro [too-early]. `home` sem `@` é [no-value], e a causa diz a versão de `@home`. Nenhum nome precisa ficar reservado para ele, porque só a dale cria nomes com `@`.
4. `default nil` em `program … path` chega com o `nil`.

## 7. O que a linguagem não tem

Três recusas ficam junto da regra delas: as aspas simples em [1.2](#12-sinais), um comando no topo do arquivo em [1.5](#15-lugar-de-cada-passo) e parar uma tarefa por falta de memória em [3.4](#34-dependências-e-paralelo).

| Não existe | Por quê |
|---|---|
| `\|`, `&&`, `>` e um shell por baixo | um cano esconde a falha do primeiro programa. `stdin`, `stdout file` e as ações de `text` cobrem os casos. O cano para a dale existe: `@pipe` |
| `max parallel`, ou outro limite de tarefas | o número certo muda de máquina para máquina, e a dale mede |
| `try`, `optional`, `continue`, `on success` | `on error`, `fail` e `skip` já dizem tudo |
| `while` | um laço sem limite pode não acabar. `check` espera, e `for` conta |
| YAML e TOML | quase todo programa dá JSON com uma opção, como `-o json` |
| erro em JSON | o texto do erro já tem lugar, causa e sugestão, para uma pessoa e para uma IA |
| pular sozinho o que não mudou, e cache | pede conhecer todas as entradas de um programa. Uma tarefa com git resolve |
| ler o `.env` sem pedir, ou por uma linha no arquivo | um `.env` esquecido muda a tarefa sem ninguém ver, e o arquivo certo muda com o ambiente |
| `check` sobre um valor, e valores divididos entre tarefas em paralelo | o valor não muda entre duas tentativas, e dividir traz erros que só aparecem às vezes |
| `retry` num `run`, e uma nova tentativa sem ninguém pedir | a dale não sabe se a falha de um programa passa sozinha, nem se repetir muda algo duas vezes. `check` repete um comando |
| cookies, certificados próprios e login em etapas num `request` | pedem guardar estado entre pedidos ou muitas opções. `run curl` cobre esses casos |
| gravar a resposta de um `request`, ou ler os bytes dela | um valor da dale é texto. `download` grava o arquivo, também com `method POST` |
| `private` | a dale já fecha um arquivo que tem um segredo |
| a distribuição dentro de `@system` | `if @system is linux` deixaria de valer num Ubuntu. Para ela existe `@system_name` |
| intervalos como `^1.2` e `~1.2` | são difíceis de ler. `>= 1.2` e `< 2` dizem o mesmo |
| opções no `--fmt` | um formato só acaba com a discussão de estilo |
