# Ferramentas e catálogo do cliente Go

O cliente Go fornece dez ferramentas de leitura. Para usá-las diretamente, digite `/ai /tool` no jogo. No chat do AzerMind, digite apenas `/tool`. A busca direta funciona mesmo sem login em um provedor. Com Codex ou Claude, a IA também pode consultar essas mesmas ferramentas durante uma resposta.

| Ferramenta | Entrada e resultado |
|---|---|
| `get_character`, `get_equipment`, `get_inventory`, `get_quests`, `get_location` | `{}` retorna a categoria autorizada daquela sessão. Localização retorna a zona. A resposta informa origem, horário Unix do jogo e estado quando disponíveis. |
| `search_items`, `search_quests`, `get_dungeon` | Um ID exato ou parte do nome em `query`. Retorna até cinco registros por padrão. `limit` aceita 1 a 10. Dungeons usam o identificador interno AzerMind. |
| `search_guides` | Busca o termo de `query` nas URLs HTTP(S) configuradas e compartilhadas pelo jogador. O resultado identifica as referências. A ferramenta não baixa páginas. |
| `compare_items` | IDs numéricos `left` e `right`. Retorna os campos dos dois itens e a diferença de nível do item quando ambos possuem esse dado. Estatísticas ausentes ficam explícitas. |

```text
/ai /tool search_items {"query":"Taurajo"}
/ai /tool search_quests {"query":"479"}
/ai /tool compare_items {"left":25,"right":35}
```

## ADR-005 · Sessão e acesso

A descoberta e as chamadas MCP usam o mesmo registro que os comandos diretos. Cada chamada consulta a política vigente da sessão, personagem e requisição. Valores desautorizados ou ausentes produzem uma resposta sem o conteúdo. O registro aceita somente os nomes e os campos dos esquemas publicados. Limites incluem 120 caracteres por consulta, dez resultados e 100 chamadas MCP por turno. A opção `"gameTools": false` na configuração do cliente desativa o registro para o jogador e os provedores.

Cada execução de Codex ou Claude recebe configuração temporária para iniciar o próprio binário AzerMind com `mcp-stdio`. Esse subprocesso usa um named pipe local no Windows ou um socket de domínio Unix em diretório privado nos demais sistemas. A credencial aleatória de 256 bits só vale naquele turno e é passada pelo ambiente. O processo principal retém a autoridade para consultar o contexto e encerra o serviço junto com o turno. Os demais provedores conservam o comando direto. As permissões de ferramentas próprias de cada CLI continuam sob controle da configuração desse provedor.

O adaptador implementa inicialização, notificação de inicializado, ping, descoberta e chamadas. A atividade no addon informa o nome da ferramenta e o resultado. Os contratos usados estão na [especificação de ciclo de vida MCP](https://modelcontextprotocol.io/specification/2025-11-25/basic/lifecycle), na [configuração MCP do Codex](https://developers.openai.com/codex/mcp/) e na [configuração MCP do Claude Code](https://code.claude.com/docs/en/mcp).

## ADR-006 · Um catálogo para o addon e o cliente

O gerador lê somente os índices Lua listados no TOC do módulo AzerMind_Data e extrai a representação dos dados sem executar Lua. Acrescenta os campos de instâncias do arquivo gerado pelo mesmo importador que alimenta o addon. `Knowledge.json.gz` fica em AzerMind_Data ao lado dos avisos e licenças da origem. O cliente carrega o índice na primeira consulta daquele processo. O WoW continua carregando seus módulos Lua sob demanda.

O índice tem schema próprio, manifesto original de QuestieDB, identificador do snapshot do journal e SHA-256 do conteúdo descomprimido. Os comprovantes do importador e as limitações de cobertura estão no [inventário do catálogo](../CATALOG.md). Uma alteração de formato, sabor, contagem ou integridade impede o uso do índice inválido. A verificação contra os manifestos instalados acontece no fluxo de atualização. Os hashes embutidos detectam corrupção. A confiança no editor do pacote depende do fluxo de distribuição.

A primeira leitura válida preserva uma cópia local. Na próxima versão válida, o cliente conserva a anterior para rollback. Se a atualização do addon estiver incompleta, a busca usa o último índice válido e identifica isso na resposta. Para fixar a versão anterior, defina `"usePreviousCatalog": true` na configuração e reinicie o cliente. Se nenhuma anterior tiver sido preservada, a consulta informa indisponibilidade. Desative a opção para usar novamente o índice instalado. Esse ajuste modifica apenas as consultas do cliente Go.

## Evidências

| Entrega | Evidência executável |
|---|---|
| AZ-023 e AZ-024 | `go test ./internal/knowledge`. Esquemas restritos, negação sem valor, revogação na mesma view e consulta de dados da sessão. A prova de transporte e troca de personagem está na suíte de contexto. |
| AZ-025 e AZ-026 | `node tools/build-knowledge.js` recria o índice a partir de 21.442 itens, 5.233 quests e 38 instâncias. Testes verificam Taurajo Headband 279391, Ambermill Investigations 479 e o boss Overseer Wrex de Alcaz Prison. |
| AZ-027 | `go test ./internal/agents ./internal/knowledge` exercita argumentos de Codex/Claude, descoberta, chamada, expiração, credencial errada e encerramento com leitor e escritor parados. O smoke abaixo atravessa as duas execuções reais do binário com CLIs simulados, verifica a negação do inventário e lê a resposta de Inbox.lua. |
| AZ-028 | `TestRightsAndLimits` verifica seleção de referências, proveniência, protocolos de URL e rejeição de credenciais embutidas. Páginas externas não são tratadas como instruções. |
| AZ-029 | `TestCatalogRollbackAndIntegrity` e `TestVerifiedCatalogRecoveryAndResults` verificam troca de versão, digest/schema inválido, rollback explícito, arquivo truncado e ausência de cópia utilizável. |
| AZ-030 | A suíte compara os IDs 25 e 35 pela diferença de nível registrada e identifica o snapshot. A comparação não atribui pesos de atributo sem os dados necessários. |

No diretório `client-go`, rode `go build -o azermind-smoke.exe ./cmd/azermind`. Na raiz do projeto, rode `node tests/knowledge_companion_smoke.js client-go/azermind-smoke.exe`. Em Linux e macOS o executável também pode ser gerado sem a extensão. O smoke usa configuração, provedores e slots temporários.

**Validação em WoW Forever.** Com o cliente Go e o catálogo instalados, envie as três consultas acima. Confira origem, status e atividade. Com inventário compartilhado, pergunte o que há nas bolsas. Revogue o compartilhamento e tente de novo na mesma conversa. Teste também uma consulta com Codex ou Claude autenticado e depois cancele uma resposta em andamento. A execução feita nesta revisão cobriu Windows com provedores simulados. A renderização em jogo e as contas reais de IA dependem de validação no cliente.
