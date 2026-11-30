# Paridade dos clientes Go e Node

Auditoria da árvore local de 27/11/2026, a partir de `1ef1beb`. O addon e o transporte continuam compartilhados. Abaixo, “verificado” indica a evidência local específica da linha. Os comandos usam um diretório temporário de jogo e provedores simulados.

| Capacidade | Implementação Node | Implementação Go | Evidência e limite |
|---|---|---|---|
| Entrada, slots e sinais | `bridge/input-transport.js`, `bridge/protocol.js` | `internal/protocol`, `internal/transport` | Fixtures de contrato e smoke do diretório AddOns. Medição em WoW está em AZ-012. |
| Seleção de Claude, Codex, Grok, Agy e Hermes | `bridge/agents.js` | `internal/agents/agents.go`, `resolve.go` | `TestBuildArguments`, `TestResumeAndPermissions`, `TestAgentParsers` e gravações Agy/Hermes. São cinco integrações de CLI. Login e disponibilidade do modelo dependem da conta local. |
| Descoberta de executável | Config, caminho nativo, PATH e shim npm | Config, `CODEX_BIN`, instalações conhecidas e PATH. Resolve executável adjacente ou usa Node para o launcher JS. | O teste dos dois processos usa um launcher JS com caminho explícito. `TestShimChoosesProviderWithoutShell` verifica a extração do caminho do shim e a preferência pelo binário nativo. O doctor usa o mesmo resolvedor do chat. |
| Permissões e retry | `allowRules` e parsers de negativas | `bridge/settings.go`, `agents/progress.go` | Retry guarda as regras oferecidas na última resposta do mesmo chat e provedor. Cancelar a permissão não inicia outra chamada. Um restart exige obter a negativa novamente. |
| Configuração e modelos | `agentConfig`, `codex-settings.js`, `model-catalogs.js` | `internal/config`, `internal/models`, `internal/bridge/settings.go` | `TestLegacyConfigAndSettingsReplay` cobre override explícito, modelos como strings, chaves desconhecidas e replay após restart. `TestSharedModelChoicesAndDiscovery` compara as escolhas embarcadas com Node, prova e relê o cache de um provedor simulado. |
| Sessões, fila, deduplicação e cancelamento | `submit`, `runJob`, `finish` | `internal/bridge`, `internal/state` | `TestCancelActiveQueuedAndShutdown`, `TestLegacyHandledAndResume` e `TestEndToEndMockAgent`. A identidade inclui chat, provedor, modelo, pasta e consentimento aplicável. Um cliente antigo pode precisar começar uma nova sessão do provedor. |
| Streaming e cancelamento de subprocessos | Eventos por provedor. Hermes entrega texto final. | JSONL em streaming, respostas finais, heartbeat e grupo de processos. Windows usa Job Object desde CreateProcess; sistemas POSIX usam grupo de processos. | `TestRunMockClaude`, `TestOwnedRunCancelsDescendantsAndSanitizesFailure`, `TestCloseKillsDescendants`, `TestInstalledProviderRecordings` e `TestMCPActivity`. O encerramento do processo e de um descendente foi exercitado no Windows. |
| Histórico, anúncio e exclusão | `transcripts.json`, hello, forget e restore em Lua | `internal/state/transcript.go`, anúncio pelo Publisher | `TestNodeTranscriptsRoundTripForget`: lê a estrutura Node incluindo timestamps, oferece uma vez por token, grava no formato anterior e descarta resposta tardia de chat excluído. Limites compartilhados de 200 mensagens por chat e 16 chats com 40 mensagens na restauração. |
| Prompt do Forever, referências, mapas e macros | `bridge/protocol.js` e `wowhead.js` | `internal/bridge/prompt.go`, `routes.go`; `internal/protocol/macros.go` | `TestStructuredReplyAcrossProviderAndSlots`, `TestForeverReferencesAndPolicy`, `TestSelectedGuidePolicyInProviderPrompt`. Clique final e renderização dos controles aguardam o jogo. |
| Contexto e ferramentas | Contexto legado por sessão | Contexto legado e capacidades adicionais anunciadas pelo Go | Os escopos e testes estão em [contexto](roadmap-context.md) e [ferramentas](roadmap-intelligence.md). |
| Exclusão mútua entre clientes | `bridge/ownership.js` | `internal/ownership`, antes da abertura de estado ou instalação de slots | `TestDuplicateStartupPreservesState` inicia ambos na ordem Go → Node e Node → Go. O segundo sai com código 2 sem alterar estado, histórico, config ou log. Após a saída do dono, o outro inicia. |
| Instalação, atualização, diagnóstico e reinício | Setup Node, supervisor e guias manuais | Pacote Windows, CLI de diagnóstico, supervisor na bandeja e rollback | Evidências e comandos estão em [distribuição](roadmap-distribution.md). Clientes novos precisam de verificação com instalação de jogo e conta reais antes de aposentar o Node. |

## ADR-001 · Migração de clientes

O cliente Go é um candidato para distribuição local. O fallback Node permanece disponível durante a validação com WoW e as cinco CLIs. Os dois clientes acessam os mesmos dados e só um pode escrever por instalação. A reserva usa um socket UDP exclusivo em `127.0.0.1`, sem enviar dados nem ler datagramas. O endereço deriva da pasta AddOns resolvida. O sistema libera a reserva ao encerrar o processo. Uma porta já ocupada, inclusive por outro programa, bloqueia a inicialização com um diagnóstico. Versões antigas de AzerMind anteriores à reserva devem ser encerradas manualmente antes da troca.

O executável Windows reaproveita o Job Object implementado na branch local `feat/go-companion` (commit `021e945`). Atribuir o grupo durante a criação cobre filhos iniciados imediatamente pelo launcher. O evento de término do processo principal encerra também os processos que ainda pertençam ao grupo. A política POSIX cobre processos que permaneçam no grupo criado para a execução. Um launcher JavaScript precisa de seu runtime instalado.

As respostas de erro de execução não incluem stderr arbitrário da CLI. A área de conversas pode exibir as negativas e os eventos do provedor. O histórico local preserva as mensagens para restaurar chats do addon.

## Reprodução

Execute os comandos no diretório `client-go`.

```sh
go test -count=1 ./internal/agents ./internal/models ./internal/state ./internal/bridge ./internal/ownership ./cmd/azermind
go test ./internal/platform/windows     # Windows
go vet ./...
```

O teste que compara os dois clientes precisa de Node no PATH. O teste Windows inicia um processo filho sob controle do teste. Os testes de contrato usam gravações existentes ou executáveis simulados.

Para a aceitação final, em uma instalação de teste do Forever, envie uma mensagem, use um segundo chat enquanto o primeiro está ativo, cancele uma resposta em andamento e troque de provedor. Confira a etapa de progresso, a resposta final, o histórico após /reload e a seleção persistida de modelo/reasoning. Repita para as CLIs com acesso na conta e para um provedor ausente. Guarde a versão da CLI e do cliente de WoW para cada resultado.

### Resultado local

Windows amd64, Go 1.24.5. A suíte Go completa e `go vet ./...` passaram. Os clientes também compilaram para Linux amd64 e macOS amd64. Os 50 testes Node selecionados de provedores, configurações, bridge e restore passaram. O detector de corridas não executou neste host porque falta um compilador C compatível e o acesso ao WSL foi negado. A execução POSIX e a validação com contas reais continuam abertas.
