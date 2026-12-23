# Medidas de velocidade da dale

Dois scripts para as medidas de [arquitetura.md, seção 6](../docs/arquitetura.md#6-as-medidas). Rodam só no macOS, com o `python3` do sistema. Feche os outros programas antes, porque eles mudam os números.

| Script | O que mede | Quanto demora |
|---|---|---|
| `speed.py` | dale, make, just, Task, Bash e zx: início, tarefa vazia, 100 tarefas, 8 em paralelo, 100 mil linhas, memória e CPU durante um `sleep 20` e tamanho instalado | cerca de 20 minutos |
| `parallel.py` | a medida "Paralelo": seis passos pesados deste repositório, com a dale e com `make -j4` | 20 voltas, cada uma de alguns minutos |

## O que precisa

- Go e o Xcode (o `make` e o compilador do `go test -race`).
- Node na versão de `website/.nvmrc`. Os scripts procuram `BENCH_NODE`, o `PATH` e o `~/.nvm`.
- Para o `parallel.py`: `website/node_modules` instalado, como diz `website/README.md`.
- Para o `speed.py`: just, Task, zx e hyperfine numa pasta temporária. Nada é instalado no computador.

```bash
export BENCH_TOOLS="$(mktemp -d)"
```

1. Baixe o arquivo para macOS da última versão de [just](https://github.com/casey/just/releases), [Task](https://github.com/go-task/task/releases) e [hyperfine](https://github.com/sharkdp/hyperfine/releases).
2. Confira o `sha256` com o `SHA256SUMS` do just e o `task_checksums.txt` do Task. O hyperfine não publica um arquivo, então compare com o que a página da versão mostra.
3. Abra cada arquivo numa pasta própria dentro de `BENCH_TOOLS`.
4. Instale o zx em outra pasta:

```bash
mkdir "$BENCH_TOOLS/zx" && cd "$BENCH_TOOLS/zx"
npm install --ignore-scripts --save-exact --cache "$BENCH_TOOLS/npm-cache" zx
```

## Como rodar

Da raiz do repositório:

```bash
python3 bench/speed.py
python3 bench/parallel.py
```

- Cada script grava um JSON e uma tabela em `bench/results/`. `--out` troca a pasta.
- `speed.py --quick` só mostra que o script funciona. O número não vale.
- `parallel.py --rounds 1 --warmup 0 --pause 0` faz o mesmo.
- Uma ferramenta que falta aparece pelo nome e fica fora.
- Os arquivos temporários ficam em `/tmp/dale-bench-*`, e o script os apaga, também depois do Ctrl-C.

No fim, apague a pasta: `rm -rf "$BENCH_TOOLS"`.

## Para a comparação ser justa

- **O mesmo trabalho.** Cada tarefa chama o mesmo programa pelo caminho completo, como `/usr/bin/true`, para nenhum shell trocar por um comando interno. Cada ferramenta usa a forma comum dela: `needs parallel`, `make -j8`, `[parallel]`, `deps`, `&` com `wait` e `Promise.all`.
- **Cache quente.** As medidas de tempo têm rodadas de aquecimento. No `parallel.py`, o cache de build do Go é frio, e o resto é quente.
- **Ordem que muda,** mediana, mínimo e máximo. O JSON tem também os quartis.
- **Histórico da dale.** Ela aprende quanto cada tarefa gasta. Por isso há uma linha à parte para os 8 `sleep` sem histórico.
- **Ambiente mínimo,** com um `HOME` temporário, para a medida não ler nem mudar o seu.
- **Memória** é o `phys_footprint` da árvore da ferramenta, sem o `sleep`. No zx, o `bash` que ele abre conta. 1 MB são 1.000.000 bytes.
- **Tamanho** é o do arquivo do programa, sem as bibliotecas do sistema. No zx, é o Node mais o pacote zx. O `bash` e o `make` da Apple trazem duas arquiteturas.
- O Bash é o `/bin/bash` 3.2 e o make é o 3.81, os que vêm no macOS.
