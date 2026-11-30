# AzerMind — Roadmap 2.x

> Documento vivo de engenharia. A implementação local foi integrada e o candidato Windows foi verificado. A seção 14 lista o estado dos 42 itens e a seção 18 reúne os resultados e os passos de aceite.

## 1. Objetivo e escopo

Tornar o AzerMind mais confiável, rápido, contextual e fácil de instalar no WoW Forever, preservando a interface nativa, a escolha de provedores de IA e as funcionalidades existentes.

**Princípios:** local-first; migração incremental; contratos versionados; ferramentas inicialmente somente leitura; privacidade por categoria; compatibilidade retroativa; nenhuma automação de ações do jogador; novos transportes condicionados à conformidade com as regras da Blizzard.

**Fora do escopo inicial:** reescrita integral, substituição de Questie/AtlasLoot/Auctionator, cloud obrigatória, RAG vetorial sem necessidade demonstrada, desktop completo e advisors independentes.

## 2. Como manter este documento

- Status: `TODO`, `IN_PROGRESS`, `BLOCKED`, `REVIEW`, `DONE`, `DEFERRED`.
- Cada tarefa tem ID permanente, dependências e critério de aceite. Não reutilizar IDs.
- Selecionar uma tarefa desbloqueada, inspecionar o código real, registrar plano e testes, implementar incrementalmente e atualizar status/evidências.
- `DONE` exige evidência de testes e validação aplicável; não confundir código escrito com funcionalidade validada in-game.
- Se uma tarefa já existir, registrar localização e evidência; não reimplementar automaticamente.
- Alterações de escopo ou arquitetura relevantes exigem ADR e entrada no changelog.
- Manter alterações locais do usuário; não fazer commits, push, publicação ou migrações destrutivas sem autorização.

## 3. Arquitetura alvo (proposta)

```mermaid
flowchart TD
    A[Lua: UI, eventos, contexto, integrações] <--> P[Protocolo versionado / transporte]
    P <--> G[Go Companion]
    G --> C[Context Store / Sessions]
    G --> T[Tool Registry]
    T --> K[Knowledge Engine / DB]
    T --> C
    G --> M[MCP / adaptadores nativos]
    M --> I[Provedores de IA]
    G --> D[CLI / Tray / Desktop opcional]
```

Lua coleta e apresenta informações. Go concentra transporte, sessões, contexto, ferramentas, provedores e diagnósticos. MCP é uma fachada do Tool Registry, não uma segunda implementação. A database deve ter uma origem versionada e formatos adequados para Lua e Go. Node permanece durante a migração até comprovação de paridade. O desenho não implica reorganizar imediatamente o repositório.

## 4. Roadmap por entregas

| Release proposta | Escopo | Gate de saída |
|---|---|---|
| Foundation | Auditoria, inventário, benchmarks, testes | Baseline reproduzível |
| Core 2.0 | Protocolo, transporte modular, Go | Paridade e estabilidade |
| Context 2.1 | Cache incremental e privacidade | Consistência e ressincronização |
| Intelligence 2.2 | Tools, MCP, dados | Respostas fundamentadas |
| Connected 2.3 | Integrações, UX | Fluxos in-game validados |
| Companion 2.4 | Instalação, tray, atualização | Instalação e rollback testados |
| 3.0 (opcional) | Desktop completo, advisors avançados | Demanda comprovada |

Numeração e ordem são propostas; ajustar conforme a auditoria. As tabelas abaixo constituem o backlog canônico.

## 5. Foundation — prioridade crítica

| ID | Tarefa | Depende de | Aceite | Status |
|---|---|---|---|---|
| AZ-001 | Auditar árvore, módulos, dependências e estado do Git | — | Inventário com caminhos reais, alterações locais e riscos | DONE |
| AZ-002 | Matriz de paridade Node/Go | AZ-001 | Cada capacidade classificada e acompanhada de evidência | DONE |
| AZ-003 | Inventário funcional e testes de regressão | AZ-001 | Fluxos críticos cobertos, lacunas documentadas | DONE |
| AZ-004 | Analisar concorrentes, licenças e regras oficiais | — | Fontes, versões, riscos e decisões registradas | DONE |
| AZ-005 | Benchmark atual | AZ-001 | Cenários, ambiente, resultados e comandos reproduzíveis | REVIEW |
| AZ-006 | Avaliar transportes candidatos | AZ-004, AZ-005 | Matriz comparativa e restrições; PoC somente após gate de conformidade | DONE |
| AZ-007 | ADR de transporte | AZ-006 | Escolha, alternativas, riscos e fallback registrados | DONE |

### Inventário funcional mínimo

Verificar, sem presumir implementação atual: chat e foco por teclado; histórico, timestamps, resend/copy/delete, cancelamento, status/ping; modelos e reasoning; guias configurados; seleção e compartilhamento de contexto; links e tooltips de itens/spells/quests; filtros, paginação e seleção de itens equipados/bolsas/banco; quests por zona/cidade e status; dungeons/raids; waypoints; opções de som e aparência; compatibilidade com outros addons; instalação e migração de dados.

### Benchmark

Registrar versão do jogo, commit, SO, hardware, tamanho das mensagens, número de amostras, latência p50/p95, falhas, duplicações, CPU idle/ativa, memória e FPS. Separar latência de transporte de latência do provedor. Definir metas somente depois da baseline.

## 6. Core 2.0 — comunicação e Go

| ID | Tarefa | Depende de | Aceite | Status |
|---|---|---|---|---|
| AZ-008 | Especificar protocolo 2.0 | AZ-007 | Contrato documentado com IDs, versões, tipos, limites e erros | DONE |
| AZ-009 | Interface de transporte | AZ-008 | Chat e provedores independentes do transporte | DONE |
| AZ-010 | Adaptar transporte existente | AZ-009 | Comportamento anterior preservado | REVIEW |
| AZ-011 | Testes de contrato Lua/Go/Node | AZ-010 | Fixtures compartilhadas e testes de falhas | DONE |
| AZ-012 | Validar transporte in-game e conformidade | AZ-011 | Evidências reais; limitações explícitas | BLOCKED |
| AZ-013 | Fechar gaps Go/Node | AZ-002 | Paridade comprovada por matriz e testes | REVIEW |
| AZ-014 | Unificar configuração e interfaces de provedores | AZ-013 | Migração compatível e configurações validadas | DONE |
| AZ-015 | Ciclo de vida de processos, cancelamento e streaming | AZ-014 | Sem processos órfãos; streaming quando suportado | REVIEW |
| AZ-016 | Release standalone Go | AZ-012, AZ-015 | Instalação e smoke tests em ambiente limpo | REVIEW |
| AZ-017 | Descontinuar Node | AZ-016 | Sem gaps exclusivos, rollback disponível, decisão aprovada | BLOCKED |

### Contrato mínimo

Mensagens de request, response, event, error, cancel e capabilities; IDs de sessão/requisição; versionamento; fragmentação e integridade quando necessárias; deduplicação; timeout/retry limitados; cancelamento idempotente; negociação de capacidades; reconexão e compatibilidade entre versões. ACK e streaming são capacidades negociadas, não garantias de todos os transportes.

### Gate de transporte

Comparar mecanismo atual de screenshots, captura de região, SavedVariables e alternativas documentadas por concorrentes (addons auxiliares e SAPI/TTS). Avaliar latência nos dois sentidos, limites de sessão/payload, reload, FPS, portabilidade, instalação, manutenção e conformidade. A existência pública de um concorrente não demonstra autorização da Blizzard. Não incorporar mecanismos incertos sem avaliação documentada; não usar leitura de memória, injeção, evasão de controles ou automação de gameplay. Preservar fallback validado.

## 7. Context 2.1

| ID | Tarefa | Depende de | Aceite | Status |
|---|---|---|---|---|
| AZ-018 | Schemas modulares de contexto | AZ-008 | Categorias, origem, timestamps e versões definidos | DONE |
| AZ-019 | Snapshots, fingerprints e cache Go | AZ-018, AZ-013 | Snapshot integral e deltas consistentes | DONE |
| AZ-020 | Eventos, coalescing e ressincronização | AZ-019 | Recuperação de delta perdido e troca de personagem | REVIEW |
| AZ-021 | Privacidade por categoria | AZ-018 | Dados desativados inacessíveis também pelas tools | REVIEW |
| AZ-022 | Seleção de contexto para IA | AZ-019, AZ-021 | Contexto relevante, limites e dados ausentes explícitos | REVIEW |

Separar contexto relativamente estável (classe, raça, equipamentos, talentos), dinâmico (localização, inventário, quests, grupo) e explícito (seleção manual). Isolar cache por personagem, reino e sessão. Distinguir dados atuais, antigos, indisponíveis e não autorizados. Não transmitir todo o cache à IA por padrão. Testar reconexão, troca de personagem, revisão divergente e revogação de consentimento.

## 8. Intelligence 2.2

| ID | Tarefa | Depende de | Aceite | Status |
|---|---|---|---|---|
| AZ-023 | Tool Registry com schemas, autorização e limites | AZ-021 | Execução validada, read-only, sem acesso arbitrário | DONE |
| AZ-024 | Tools de personagem | AZ-019, AZ-023 | get_character, get_equipment, get_inventory, get_quests, get_location | REVIEW |
| AZ-025 | Pipeline de dados compartilhado Lua/Go | AZ-001 | Dados versionados com origem e compatibilidade | DONE |
| AZ-026 | Tools de pesquisa | AZ-023, AZ-025 | search_items, search_quests, get_dungeon | DONE |
| AZ-027 | MCP local e adaptadores de provedores | AZ-024, AZ-026 | Testes de discovery, chamadas e erros; acesso restrito | REVIEW |
| AZ-028 | Pesquisa de guias e proveniência | AZ-025, AZ-023 | Fontes identificáveis; conteúdo externo tratado como dados | DONE |
| AZ-029 | Atualizações de database | AZ-025 | Integridade, compatibilidade e rollback | DONE |
| AZ-030 | Comparação de itens e tools adicionais | AZ-027 | Resultados testáveis e fontes declaradas | DONE |

Priorizar dados específicos do Forever. Usar IDs, índices e pesquisa textual antes de embeddings. Cada tool deve retornar status, origem e freshness quando aplicável. Proteger contra prompt injection em guias e conteúdo externo; ferramentas não podem executar comandos arbitrários, acessar arquivos sem escopo ou automatizar ações no jogo. MCP local com acesso restrito e permissões do contexto aplicadas centralmente.

## 9. Connected 2.3 — integrações e UX

| ID | Tarefa | Depende de | Aceite | Status |
|---|---|---|---|---|
| AZ-031 | Adaptadores opcionais Questie/TomTom | AZ-023 | APIs verificadas no Forever; ausência não causa erros | REVIEW |
| AZ-032 | Auctionator/Syndicator/AtlasLoot | AZ-031 | Dados disponíveis com origem e idade; fallback | REVIEW |
| AZ-033 | Ask AzerMind sob o cursor | AZ-024 | Atalho com contexto correto e compartilhamento autorizado | REVIEW |
| AZ-034 | Activity/status das tools | AZ-027 | Estados reais, falhas compreensíveis e cancelamento | REVIEW |
| AZ-035 | Respostas estruturadas | AZ-026 | Cards/links seguros; fallback textual; cliques do jogador | REVIEW |
| AZ-036 | Quick actions e melhorias de histórico | AZ-033 | Fluxos úteis sem regressões de layout | REVIEW |
| AZ-037 | Details!/WeakAuras e outros | AZ-032 | Demanda e compatibilidade comprovadas | DEFERRED |

Preservar identidade visual de papel/couro, ícones, espaçamentos e configurações. Não redesenhar todo o chat. Integrações opcionais com APIs públicas/compatíveis; waypoints definidos ou confirmados pelo jogador. Dados de AH são históricos/último estado conhecido quando não houver atualização disponível.

## 10. Companion 2.4 — distribuição

| ID | Tarefa | Depende de | Aceite | Status |
|---|---|---|---|---|
| AZ-038 | Instalador/detecção WoW e provedores | AZ-016 | Setup limpo, caminhos configuráveis, preservação de dados | REVIEW |
| AZ-039 | System tray e diagnósticos | AZ-038 | Estado, logs sanitizados, auto-start opcional | REVIEW |
| AZ-040 | Atualizador e rollback | AZ-038, AZ-029 | Artefatos verificados e recuperação de falha | DONE |
| AZ-041 | Desktop completo | AZ-039 | ADR de framework e demanda demonstrada | DEFERRED |
| AZ-042 | Advisors avançados offline | AZ-030 | Regras determinísticas validadas e demanda demonstrada | DEFERRED |

Não assumir Wails ou outro framework antes do ADR. O executável Go não implica eliminar dependências externas exigidas pelos provedores. Publicação de releases deve respeitar licenças e regras do jogo.

## 11. Sprint inicial — Foundation + primeiro corte do Core

Objetivo: obter baseline confiável e modularizar o transporte existente sem regressões. Dividir em fatias pequenas; não iniciar todas de uma vez. Sem estimativa de duração até AZ-001.

- [x] AZ-001 — auditoria do repositório
- [x] AZ-002 — paridade Go/Node
- [x] AZ-003 — inventário/testes de regressão
- [x] AZ-004 — concorrentes/licenças/conformidade
- [ ] AZ-005 — benchmark atual
- [x] AZ-006 — avaliação de candidatos
- [x] AZ-007 — ADR do transporte
- [x] AZ-008 — protocolo 2.0
- [x] AZ-009 — interface de transporte
- [ ] AZ-010 — adaptação do transporte existente
- [x] AZ-011 — testes de contrato
- [ ] AZ-012 — validação in-game

O checklist é uma visão do sprint; status canônico permanece nas tabelas. Sincronizar ambos após cada tarefa. Se AZ-006 ficar bloqueada por conformidade, registrar e considerar ADR que mantenha apenas o mecanismo existente validado, sem impedir melhorias independentes.

## 12. Definition of Done

- Código revisado e funcional, com testes unitários, integração/contrato e regressão pertinentes.
- Comandos e resultados de validação registrados; falhas e testes não executados explícitos.
- Compatibilidade com versões, configurações e históricos preservada ou migração aprovada.
- Casos de erro, timeout, desconexão, cancelamento e dados inválidos tratados.
- Dados sensíveis, tokens e conteúdo de conversas não aparecem em logs por padrão.
- Validação in-game quando aplicável; se não executável, manter `REVIEW` ou `BLOCKED`.
- Documentação, ADRs e status atualizados; nenhuma regressão conhecida omitida.

## 13. Decisões arquiteturais pendentes

| ADR | Assunto | Estado |
|---|---|---|
| ADR-001 | Go como cliente principal e estratégia de migração Node | Aceito para implementação local · docs/roadmap-parity.md |
| ADR-002 | Transporte e limites de conformidade | Aceito para desenvolvimento local · docs/roadmap-foundation.md |
| ADR-003 | Contrato de protocolo e compatibilidade | Aceito · docs/roadmap-transport.md |
| ADR-004 | Identidade de sessão, cache e privacidade | Aceito para implementação local · docs/roadmap-context.md |
| ADR-005 | MCP local e isolamento de ferramentas | Aceito para implementação local · docs/roadmap-intelligence.md |
| ADR-006 | Origem, licença e atualização da database | Aceito para implementação local · docs/roadmap-intelligence.md |
| ADR-007 | Distribuição, assinatura/verificação e rollback | Aceito para candidato Windows local · docs/roadmap-distribution.md |
| ADR-008 | Framework desktop | Adiado |

### Template ADR

```markdown
# ADR-NNN — Título
Status: Proposed | Accepted | Rejected | Superseded
Data:
Contexto:
Alternativas:
Decisão:
Consequências e riscos:
Evidências e fontes:
Condições para revisão:
```

## 14. Registro de execução

Cada linha remete aos arquivos, comandos, resultados e passos manuais da entrega. `REVIEW` indica o critério que ainda depende de observação. Os itens adiados preservam o escopo original.

| ID | Status | Evidências | Aceite observado e pendência |
|---|---|---|---|
| AZ-001 | DONE | [foundation](docs/roadmap-foundation.md) | Mapa dos módulos, estado inicial da main e da segunda worktree, versões, alterações locais e suíte de partida. |
| AZ-002 | DONE | [parity](docs/roadmap-parity.md) | Matriz por capacidade com caminho em Node/Go, testes e limitações de cada implementação. |
| AZ-003 | DONE | [connected](docs/roadmap-connected.md) | Inventário dos fluxos de chat, catálogo, mapa, histórico, configurações e instalação, com a suíte que cobre cada fluxo. |
| AZ-004 | DONE | [foundation](docs/roadmap-foundation.md) | Quatro projetos comparados com versões publicadas, licenças do addon, fontes primárias e regra de distribuição. |
| AZ-005 | REVIEW | [Medição no Forever](docs/benchmark-in-game.md) | Build 71139, 17/17 na linha de base. Primeira coleta do perfil compacto, 4/4 concluídos com recibo, um pulso por pergunta e exposição p95 de 404 ms. Houve 12 aparições adicionais de contexto. Na série ampliada de perguntas curtas, 25/25 com recibo e resposta, exposição p95 de 406 ms, zero reenvios e zero aparições de contexto. A série multipart também fechou com 21/21 recibos e respostas, exposição p95 de 1.226 ms e zero reenvios. No ensaio de reload em 30/11, 2/2 respostas chegaram pelo Inbox, com zero aparições de contexto. O jogo exibiu o erro de recuperação do pedido 498 após a interrupção. O reenvio manual da mesma pergunta (499) recebeu uma resposta no mesmo chat. A coleta de 181,7 s encerrou com um erro esperado, um sucesso e zero pendências. |
| AZ-006 | DONE | [foundation](docs/roadmap-foundation.md) | Matriz por direção, latência conhecida, restrições, instalação e conformidade. Nenhum canal experimental foi habilitado. |
| AZ-007 | DONE | [foundation](docs/roadmap-foundation.md) | ADR-002 mantém os canais existentes e define critérios para reabrir a decisão após medição real e esclarecimento das regras. |
| AZ-008 | DONE | [transport](docs/roadmap-transport.md) | ADR-003 e fixtures definem IDs, limites, F1/F2 e compatibilidade. A extensão negociada AMCTX2 distingue entrega, aplicação da revisão e resposta final. |
| AZ-009 | DONE | [transport](docs/roadmap-transport.md) | Captura e polling entregam jobs aos mesmos consumidores. Testes exercitam os adaptadores e o envio para o provedor. |
| AZ-010 | REVIEW | [transport](docs/roadmap-transport.md), [medições](docs/benchmark-in-game.md) | O caminho por pixel entregou respostas no Forever com contexto reduzido e multipart. Codec Lua/Windows, SavedVariables, slots, reenvio e fallback passaram em simulação. O reload com pedido pendente passou no Forever em 30/11 (2/2). A interrupção durante o pedido 498 produziu o aviso de reenvio esperado no jogo. O pedido 499 confirmou a retomada no mesmo chat. Ambos os resultados chegaram por consulta agendada. No candidato da seção 20, testes com Lua, decodificador e Go exercitaram pulsos, perda de captura e reparo. |
| AZ-011 | DONE | [transport](docs/roadmap-transport.md) | Fixture compartilhada Lua/Node/Go, UTF-8, duplicatas, checksum, expiração, compatibilidade e recuperação. |
| AZ-012 | BLOCKED | [Medição no Forever](docs/benchmark-in-game.md) | A linha de base de 17 pedidos e as coletas por etapa confirmaram o caminho por pixel no Forever. Os quatro pedidos instrumentados (um multipart e três de contexto reduzido) terminaram por leitura agendada. O reload com pedido pendente foi confirmado em 30/11. A captura do pedido 498 confirma o aviso de interrupção. O reenvio 499 concluiu no mesmo chat. O relatório confirma dois recibos, zero reenvios automáticos e zero fallback. A evidência de conformidade continua pendente. O perfil compacto tem aceite separado no mesmo build. |
| AZ-013 | REVIEW | [parity](docs/roadmap-parity.md) | Cinco adaptadores, histórico, mapas, macros, pesquisa, modelos e coordenação de processos exercitados localmente. Falta paridade observada com as CLIs autenticadas. |
| AZ-014 | DONE | [parity](docs/roadmap-parity.md) | Leitura da configuração anterior, precedência de opções, refresh e replay de configurações testados. Campos desconhecidos preservados. |
| AZ-015 | REVIEW | [parity](docs/roadmap-parity.md) | O jogador confirmou no Forever que cancelou uma resposta em andamento e conseguiu enviar a próxima no mesmo chat. Os testes locais cobrem também fila, streaming e encerramento de subprocessos. Ainda falta validar os eventos de streaming e o comportamento dos demais provedores no jogo. |
| AZ-016 | REVIEW | [distribution](docs/roadmap-distribution.md) | Candidato instalado em prefixo limpo e na instalação do jogador. No Forever, a busca direta funcionou após instalar o catálogo do addon e o Codex respondeu em linguagem natural. A liberação continua vinculada a AZ-012 e AZ-015. |
| AZ-017 | BLOCKED | [parity](docs/roadmap-parity.md) | Manter Node como fallback até AZ-012, AZ-013 e AZ-016 aceitos e decisão explícita de descontinuação. |
| AZ-018 | DONE | [context](docs/roadmap-context.md) | ADR-004 define categorias, consentimento, identidade opaca, versão, origem, horário e limites do pacote. |
| AZ-019 | DONE | [context](docs/roadmap-context.md) | Cache Go em RAM com base por personagem e revisão confirmada. Testes Lua e Go cobrem referência sem valores repetidos, diferenças em equipamento, bolsas, missões e progresso, isolamento por reino, revogação e rejeição atômica de deltas inválidos. |
| AZ-020 | REVIEW | [context](docs/roadmap-context.md) | Implementado, pendente de validação no jogo. AMCTX2 acumula mudanças ordinárias durante ociosidade. A próxima pergunta envia diferenças contra a revisão confirmada. Perda da base, reparo com o mesmo ID e troca A → B → A passaram em testes. |
| AZ-021 | REVIEW | [context](docs/roadmap-context.md) | Em 29/11 o jogador confirmou a revogação com rascunho aberto após salvar a configuração. No Forever, get_equipment retornou denied, depois current ao habilitar, e voltou a retornar apenas {"status":"denied"} após revogar (pedidos 335 e 345 sem dados de equipamento). Validação no jogo da troca de personagem adiada a pedido do jogador, que não tem alt. No novo candidato, Config → Character mantém as escolhas e a simulação A → B → A passou. |
| AZ-022 | REVIEW | [context](docs/roadmap-context.md) | Seleção por tema, orçamento, ausência, antiguidade e proveniência testados. No Forever, o jogador confirmou em 30/11 que “e agora?” após uma compra trouxe o saldo atualizado. Falta conferir perguntas de progressão com guia e categorias parciais. O candidato reutiliza contexto e evidência da pergunta somente sob a política autorizada. |
| AZ-023 | DONE | [intelligence](docs/roadmap-intelligence.md) | Registro de dez ferramentas somente leitura, schemas e limites. Casos de argumento inválido, limite de chamadas e negação cobertos. |
| AZ-024 | REVIEW | [intelligence](docs/roadmap-intelligence.md) | A consulta direta de equipamento retornou dados reais no Forever com status e freshness `current`, fonte `WoW client`. A captura mostra os itens e as quebras de linha escapadas do JSON da ferramenta. Outras categorias e a troca para um alt ainda aguardam aceite no jogo. |
| AZ-025 | DONE | [intelligence](docs/roadmap-intelligence.md) | Índice gerado a partir dos chunks Lua do próprio TOC e do journal do addon. A reconstrução em diretório temporário confere o artefato embarcado. |
| AZ-026 | DONE | [intelligence](docs/roadmap-intelligence.md) | Testes contra o índice instalado. Captura do jogador em 29/11/2026 confirma no Forever que `search_items` para Taurajo retornou `ok`, Taurajo Headband (279391), nível exigido 18 e nível do item 23, com fonte QuestieDB 1.0.12. |
| AZ-027 | REVIEW | [intelligence](docs/roadmap-intelligence.md) | Binário, CLIs simuladas, subprocesso MCP e Inbox exercitados. Em 29/11 o Claude retornou 401 por token expirado. A busca direta funcionou e o Codex respondeu no jogo. Na mesma conversa, o registro da sessão confirmou uma chamada MCP real de Codex a search_quests para Bring the End. Retornou ok, ID 3341, nível mínimo 37 e nível da missão 42. A validação autenticada com Claude continua pendente. |
| AZ-028 | DONE | [intelligence](docs/roadmap-intelligence.md) | Busca nas referências autorizadas, origem e validação de URL. A leitura do conteúdo externo cabe ao provedor com web permitida. |
| AZ-029 | DONE | [distribution](docs/roadmap-distribution.md) | Pacote completo e configuração anterior parcial testados. Chunk ausente ou backup adulterado foi rejeitado. Recuperação após interrupção e rollback passaram. |
| AZ-030 | DONE | [intelligence](docs/roadmap-intelligence.md) | Comparação de dois IDs com campos e origem do snapshot, diferença de nível quando conhecida e cobertura de atributos explícita. |
| AZ-031 | REVIEW | [connected](docs/roadmap-connected.md) | Implementado, pendente de validação no jogo. APIs das versões instaladas de Questie e TomTom inspecionadas; ausência e erro simulados. |
| AZ-032 | REVIEW | [connected](docs/roadmap-connected.md) | Implementado, pendente de validação no jogo. Auctionator/Syndicator instalados inspecionados. AtlasLootClassic verificado contra upstream e simulado. |
| AZ-033 | REVIEW | [connected](docs/roadmap-connected.md) | Implementado, pendente de validação no jogo. Atalho e `/azermind cursor` geram rascunho e revalidam consentimento antes de enviar. |
| AZ-034 | REVIEW | [connected](docs/roadmap-connected.md) | Implementado, pendente de validação no jogo. Eventos reais do registro produzem estados de execução e falha sem expor os argumentos. |
| AZ-035 | REVIEW | [connected](docs/roadmap-connected.md) | Em 29/11 o jogador confirmou que o clique em Taurajo Headband (279391) funcionou na resposta original do Codex após corrigir Links.lua. Hover e clique cobertos também no simulador. A captura de Bring the End confirma o link e o tooltip da missão. O nível mínimo só aparecia no resumo da resposta, que a interface ocultava. A renderização agora preserva resumos com texto adicional. Falta confirmar a exibição desse nível após atualizar o addon, a abertura do diário e os links de instância. |
| AZ-036 | REVIEW | [connected](docs/roadmap-connected.md) | Implementado, pendente de validação no jogo. Busca no histórico e ação contextual testadas via Lua; verificar layout e foco nas escalas usadas. |
| AZ-037 | DEFERRED | [connected](docs/roadmap-connected.md) | Details!/WeakAuras aguardam demanda e compatibilidade comprovadas conforme o escopo original. |
| AZ-038 | REVIEW | [distribution](docs/roadmap-distribution.md) | Na máquina do jogador a instalação preservou os 14.802 slots. Foi necessário atualizar o addon separadamente para incluir o índice. Setup limpo e caminhos personalizados exercitados em pasta isolada. Dependência de AZ-016 em revisão. |
| AZ-039 | REVIEW | [distribution](docs/roadmap-distribution.md) | Tray, logs sanitizados e diagnóstico testados. Confirmar ícone, menus e autostart no Explorer da sessão interativa. |
| AZ-040 | DONE | [distribution](docs/roadmap-distribution.md) | Instalação versionada e rollback testados com digest incorreto, pacote inválido e versão anterior adulterada. Distribuição pública é decisão separada. |
| AZ-041 | DEFERRED | [distribution](docs/roadmap-distribution.md) | Desktop completo depende de demanda e ADR de framework. |
| AZ-042 | DEFERRED | [intelligence](docs/roadmap-intelligence.md) | Advisors offline avançados permanecem adiados até haver demanda e regras determinísticas validadas. |

### Template de tarefa

```markdown
### AZ-NNN — Título
- Status:
- Objetivo:
- Dependências:
- Arquivos reais identificados:
- Plano de implementação:
- Critérios de aceite:
- Testes previstos:
- Evidências de execução:
- Riscos / bloqueios:
- Decisões tomadas:
- Próximo passo:
```

## 15. Referências a verificar na auditoria

- AzerMind: https://github.com/mateusmaaia/AzerMind-wow
- Forever AI Companion: https://github.com/lucasmenares/forever-ai-companion
- Spellmind: https://github.com/jcouser/spellmind
- Wisp: https://wisp.fedeya.sh/en
- Seer: https://github.com/heto-m/wow-seer

A [auditoria das referências e licenças](docs/roadmap-foundation.md) registra as fontes verificadas em 27/11/2026 e as limitações de cada comparação.

## 16. Changelog do roadmap

| Data | Versão | Mudança |
|---|---|---|
| 2026-11-27 | 0.1 | Consolidado roadmap revisado em backlog iterável; todas as tarefas não auditadas permanecem pendentes |
| 2026-11-27 | 0.2 | Integradas e testadas as entregas locais de transporte, cliente Go, contexto, ferramentas, UI e distribuição. Os testes no Forever, a decisão sobre o Node e os itens adiados estão identificados por ID. |
| 2026-11-30 | 0.3 | AZ-005: instrumentação por etapa no addon e nas bridges Go/Node, incluindo a origem da leitura terminal. Candidato Windows validado em instalação isolada. A coleta de 17 pedidos permanece como referência anterior à instrumentação. |
| 2026-11-30 | 0.4 | Seção 20 implementada no addon e no companion Go. O contexto confirmado acompanha o personagem, o sinal de ACK acorda a leitura de um recibo identificado, a faixa usa pulsos escuros e o compartilhamento fica em Config → Character. O aceite visual e a meta de exposição dependem da nova coleta no Forever. |

## 17. Instrução para o próximo ciclo de desenvolvimento

Continuar pelos gates em `REVIEW` e `BLOCKED`. Usar os roteiros reais de transporte, privacidade, UI, provedores e distribuição da seção 14. Registrar a versão do WoW, versões dos addons e das CLIs utilizadas, cenário e resultado. Uma aprovação de release ou de retirada do Node exige decisão separada.

## 18. Execução local de 27/11/2026

Registro inicial na `main` (`1ef1beb`). A [auditoria e ADR-002](docs/roadmap-foundation.md) registra as duas worktrees, o trabalho local preservado, os quatro concorrentes, as licenças e as opções de transporte. A suíte Node inicial passou nos 349 testes e nos 16 casos do decodificador Windows. A retirada do Node continua bloqueada por paridade, validação no jogo e aprovação explícita.

**Segunda integração.** As fixtures compartilhadas passaram em Lua, Node e Go. A instalação isolada carregou o addon conforme o TOC, verificou as funções de contexto/cursor/histórico e comparou os bytes de `Knowledge.json.gz`. O teste `TestStructuredReplyAcrossProviderAndSlots` percorreu provedor simulado, criação do arquivo de rota, Inbox, dois slots, macro e reinício do Go. A confirmação de aparência exige o WoW Forever instalado (1.60.1.71139).

**Catálogo.** O smoke do instalador Windows aplicou o pacote íntegro usando o executável compilado. `TestRealCatalogUpdateAndRollback` e `TestRecoverInterruptedMultiPackSwap` exercitaram os quatro diretórios, uma instalação parcial anterior e uma interrupção entre renomeações. Inbox e SavedVariables permaneceram preservados.

**Aceite local do candidato.** Dos 42 itens, 19 estão concluídos, 18 em revisão, 2 bloqueados e 3 adiados conforme o escopo inicial. A suíte Node passou em 368/368 testes, com outros 16/16 casos no decodificador Windows. `go test -count=1 -timeout 90s ./...` e `go vet ./...` passaram no Windows. O cliente de linha de comando compilou para Linux amd64 e macOS arm64. A verificação da política de prompt gerada também passou.

O instalador foi exercitado em um diretório de jogo temporário. Criou 14.802 arquivos de resposta na primeira instalação e preservou todos na segunda. O ensaio verificou diagnóstico, leitura da bridge, atualização, rejeição de arquivos adulterados, retorno à versão anterior e preservação de dados. O arquivo do addon montado para QA passou na comparação do TOC, dos atalhos e dos 25 módulos Lua com a árvore de trabalho. O executável Go enviou e recebeu chamadas MCP por provedores Codex e Claude simulados, rejeitou leituras privadas e entregou o resultado na `Inbox.lua`. Os ensaios locais não usaram contas reais de IA.

| Entrega local | SHA-256 |
|---|---|
| [Cliente Windows amd64](releases/client-candidate/validated/AzerMind-Client-windows-amd64-deb2e1d9a4bf.zip) | `deb2e1d9a4bff80b9586f87739bc063c77d60a41057564193ca17a654c4daa92` |
| [Gerenciador PowerShell](releases/client-candidate/validated/Client.ps1) | `be568e7af0e4a4fcca884ef15e219bb10532a50017a23f7f082e13fee9ea2392` |

O teste de instalação em Windows PowerShell também cobre o caso de abrir o terminal em outra pasta, entrar no diretório do ZIP com `cd` e instalar usando `-Archive .\nome-do-arquivo.zip`. O gerenciador resolve os caminhos relativos a partir da pasta atual do PowerShell.

No PowerShell, a partir da raiz do repositório e com o addon já instalado, estes comandos verificam o gerenciador local, instalam o ZIP acima e executam o diagnóstico. O gerenciador aceita `-Wow` para selecionar uma instalação personalizada.

```powershell
$package = Join-Path $PWD 'releases/client-candidate/validated'
$manager = Join-Path $package 'Client.ps1'
if ((Get-FileHash $manager).Hash -ne 'be568e7af0e4a4fcca884ef15e219bb10532a50017a23f7f082e13fee9ea2392') { throw 'SHA-256 do gerenciador divergente' }
$zip = Join-Path $package 'AzerMind-Client-windows-amd64-deb2e1d9a4bf.zip'
& $manager Install -Archive $zip -SHA256 'deb2e1d9a4bff80b9586f87739bc063c77d60a41057564193ca17a654c4daa92'
$client = Join-Path $env:LOCALAPPDATA 'AzerMindClient/Client.ps1'
& $client Doctor
& $client Start
```

**Próximo aceite no Forever, implementado, pendente de validação no jogo.**

1. Com o jogo fechado, instalar o addon desta árvore seguindo o [README](README.md) e o cliente conforme o [roteiro de distribuição](docs/roadmap-distribution.md). Reabrir o Forever, habilitar o AzerMind e os pacotes de dados e conferir conexão, ícone e menu da bandeja no Explorer.
2. A busca direta, a resposta do Codex e o clique em Taurajo já funcionaram no jogo. O registro MCP confirmou a busca da missão Bring the End e a captura confirmou o tooltip. Após atualizar AzerMind.lua, conferir o nível mínimo no histórico. O estado visual da ferramenta durante a execução continua pendente. Preparar outra pergunta com `/azermind cursor`, revogar a permissão antes de enviar e repetir após trocar de personagem. Seguir as matrizes de [contexto](docs/roadmap-context.md), [integrações](docs/roadmap-connected.md) e [provedores](docs/roadmap-parity.md).
3. Medir pixel e reload com `/azermind bench start` e `/azermind bench stop`, incluindo uma interrupção e a recuperação da bridge conforme o [roteiro de medição](docs/benchmark-in-game.md). Guardar cada relatório com as versões e o cenário. Capturar os três estados da interface nas três dimensões e registrar as dez interações na [ficha desta versão](art/grimoire/reviews/9e66eb22adfb716b033768f350dbd9022ba887c16dddfd806ad82986160e6dc9/review.json). O pacote público do addon aguarda esse aceite visual.
4. AZ-012 requer também evidência de conformidade aplicável ao transporte. AZ-017 requer o aceite de paridade e distribuição e uma decisão explícita de retirar o Node. O fallback permanece disponível. AZ-037, AZ-041 e AZ-042 continuam adiados.

## 19. Candidato local para o benchmark por etapa

O [cliente Windows para a nova coleta](releases/client-candidate/benchmark-stages/AzerMind-Client-windows-amd64-bf9f663bcdf1.zip) tem SHA-256 `bf9f663bcdf1d65bbb8c411777fdf5b365399c733888c3ba2eb38f5dc099b766`. Usar o gerenciador Windows instalado e a operação `Update`, atualizar os módulos `AzerMind.lua` e `Bench.lua`, iniciar a bandeja e recarregar a interface no Forever.

Validações locais: 370 testes Node/Lua, decodificador Windows, suíte Go e `go vet`; instalação, atualização, diagnóstico e rollback em prefixo de teste. A [primeira coleta por etapa no jogo](docs/benchmark-in-game.md) confirmou os três intervalos e uma leitura agendada.

## 20. Plano de ACK, faixa discreta e contexto incremental

Implementado localmente em 30/11/2026 para AZ-005, AZ-008, AZ-010, AZ-012 e AZ-018 a AZ-022. As três primeiras etapas passaram por validação local. A quarta inclui o aceite que depende de observação no Forever. Os resultados anteriores da seção 19 pertencem ao candidato anterior à faixa compacta.

**Experiência pretendida.** O jogador pode deixar o compartilhamento habitual ligado. Trocar equipamento, aceitar uma missão e ganhar ouro enquanto joga atualiza a cópia local do addon. Com o chat ocioso, essas mudanças ordinárias não acendem a faixa. No próximo envio, o companion recebe o que mudou desde a última confirmação. A faixa some após a entrega e o chat pode continuar aguardando a IA. Uma revogação de acesso tem prioridade sobre o agrupamento.

**Ponto de partida.** `ContextSync.lua` já observa eventos, agrupa alterações por até uma janela de 10 s e emite diferenças por categoria em mensagens de evento. Mesmo assim, `ContextPacket` reconstrói as seções habilitadas e cada pergunta no protocolo v1 envia um snapshot completo. `SayHello("event")` pode mostrar a faixa sem pergunta. O cliente Go já guarda o contexto estruturado em RAM e seleciona campos para o prompt. A v1 usa o próximo snapshot completo para reparar uma perda. Na medição de três perguntas com 116 B, houve três respostas e zero ACKs explícitos observados. Os 60–174,5 ms até decodificar são estimativas e não medem quanto tempo a faixa ficou visível.

### 1. Medir e tornar confiável a confirmação

- Um único responsável define primeiro o contrato compartilhado entre Lua, Go e Node, incluindo capacidades negociadas e fixtures de compatibilidade. Distinguir três fatos: pedido recebido integralmente, revisão de contexto aplicada e resposta final disponível. A mesma mensagem pode confirmar os dois primeiros quando ambos forem verdadeiros.
- Instrumentar `Bench.lua`, a fila de saída e a publicação do recibo. Registrar por ID quando a faixa aparece e some, motivo do envio (pergunta, contexto, conexão ou controle), decodificação completa, emissão/erro do ACK e observação pelo addon. Separar publicação da resposta e espera pela leitura. Usar durações de cada processo e identificar estimativas entre relógios. Registrar contagens e tamanhos sem conteúdo do personagem.
- Rastrear o sinal de ACK já emitido pelo Go e a rotina `CheckSignal` do Lua. Confirmar após validar todos os fragmentos e admitir o pedido, antes de aguardar o provedor. Vincular o recibo à sessão e ao ID completo. Presença da bridge ou um sinal reaproveitado pode acordar o leitor, mas não confirma uma revisão de contexto. Repetir um ID confirma novamente a entrega e executa a pergunta uma vez.
- **Aceite:** provedor simulado deliberadamente lento, recibo observado antes da resposta, fila liberada para o ID correto. Injetar perda do sinal, recibo atrasado de outra sessão, duplicata e multipart incompleto. A pergunta deve continuar recuperável, com causa observável quando o ACK faltar.

### 2. Reaproveitar o cache e transmitir só mudanças

**Decisão de produto aprovada em 30/11/2026.** O jogador escolhe as categorias em Config e a preferência continua valendo nas próximas perguntas. O fluxo normal do chat usa essa escolha automaticamente. Preservar as preferências existentes ao atualizar o addon e manter disponível o envio explícito de um link de item ou missão.

**Retorno a um personagem.** O addon identifica automaticamente cada combinação de personagem e reino com uma chave opaca estável. A sessão ativa só pode consultar a memória daquele personagem, dentro das permissões atuais. Ao voltar de B para A com o companion ainda aberto, conferir a base de A antes de reutilizá-la e enviar apenas as mudanças quando a base coincidir. Se a memória ou a base estiver ausente, reconstruí-la uma vez. O teste A → B → A deve cobrir nomes iguais em reinos diferentes e uma permissão revogada antes do retorno. A separação pode ser validada no simulador sem exigir um alt do jogador.

- Manter duas referências no addon: estado local observado e última revisão **confirmada pelo companion**. Eventos invalidam apenas os coletores afetados. Recolher uma vez por sequência de mudanças e materializar somente as partes alteradas. Antes de enviar, atualizar dados voláteis ou sem evento confiável, como posição, conforme a permissão. Observar novamente uma categoria tem significado distinto de simplesmente reutilizar seu valor antigo.
- Na primeira sincronização, enviar a base autorizada. Depois, uma pergunta sem mudanças leva apenas a referência à revisão. Havendo mudanças, anexar o delta à pergunta. Durante uma consulta ativa que precisa de dados novos, permitir sincronização agrupada das categorias autorizadas. Fora de uma consulta, acumular alterações ordinárias para o próximo envio. Cobrir também observações automáticas que hoje entram no texto da pergunta para que elas não dupliquem o contexto silenciosamente. Links inseridos manualmente continuam sendo parte da pergunta.

| Dado | Unidade de atualização | Exemplo de aceite |
|---|---|---|
| Equipamento | Slot e propriedades que afetem a comparação, incluindo modificadores | Trocar o elmo envia o novo elmo. Desequipá-lo limpa o slot. Os outros slots não reaparecem no pacote. |
| Bolsas | Slot e quantidade, respeitando o modo desligado, resumido ou completo | Consumir uma poção atualiza a pilha. A última unidade remove a entrada. O modo resumido não revela os slots. |
| Missões | ID e mudanças verificáveis de estado ou objetivo | Aceitar, progredir e ficar pronta para entrega alteram apenas a missão afetada. Remoção do diário, abandono e entrega só recebem estados que a API permite distinguir. |
| Dinheiro e XP | Saldo absoluto em cobre e progresso de XP como campos independentes | Saquear duas vezes antes da pergunta envia o saldo final uma vez. Saldo zero é um valor válido. Reaplicar o pacote não duplica ouro. |

- Reutilizar o cache em RAM do Go com escopo de sessão, personagem/reino opaco, revisão e política. Aplicar deltas de forma atômica, apenas sobre a base correta. Distinguir remoção explícita, dado indisponível, antigo e permissão revogada. Orçamento excedido ou leitura incompleta não podem apagar um slot ou uma missão. O provedor e as ferramentas consultam a mesma visão autorizada, com origem e data da observação.
- Se houver várias mudanças em voo, preservar as posteriores até a confirmação da revisão correspondente. Reinício do companion, revisão divergente, troca de personagem ou perda de delta exigem nova base autorizada antes de responder usando esses dados. Recuperar a mesma pergunta sem duplicar a chamada ao provedor. Revogar uma categoria invalida a visão anterior, os deltas enfileirados e o acesso pelas ferramentas, inclusive em conversas abertas. Pares sem a nova capacidade continuam no formato atual. A primeira versão mantém o cache estruturado em RAM e recompõe a base após reinício.
- **Aceite:** duas perguntas seguidas sem mudanças reenviam zero bytes de valores de equipamento, bolsas, missões e saldo. Cada mutação da tabela resulta no mesmo estado que um snapshot integral. Simular perdas, duplicatas, ordem invertida, duas conversas, reinício, dados antigos e revogação enquanto existe um recibo pendente. A troca de personagem pode ser coberta em simulação até haver um alt disponível.

### 3. Reduzir área e duração da faixa

- Com o contrato de ACK definido, desenvolver em paralelo ao cache uma geometria compacta junto à borda superior e uma paleta discreta com contraste decodificável. Negociar o novo formato antes de usá-lo. Testar no decoder real escalas de UI, resolução, brilho e FPS. Medir área em pixels e tempo **efetivamente visível**, inclusive em envios multipart.
- Para perguntas de um quadro, experimentar um pulso curto com alvo inicial de p95 de até 0,5 s de exposição acumulada por pedido no cenário normal. Para multipart, exibir só os quadros necessários e medir separadamente. Se o recibo se perder, manter uma fila com reenvio limitado e o fallback atual. Ocultar o quadro encerra a exposição visual; somente um recibo válido confirma a entrega. Nenhum quadro de contexto deve reaparecer por uma mudança ordinária enquanto a conversa estiver ociosa.
- **Aceite:** a faixa some mesmo com IA lenta, a bridge recupera o envio se perder a primeira captura e cada pergunta gera uma resposta. Comparar o perfil novo ao atual antes de promovê-lo a padrão. O alvo de meio segundo é uma meta de teste.

### 4. Validar o fluxo que o jogador usa

1. Rodar fixtures Lua/Go/Node, decoder Windows e testes de falhas usando addon e bridge novos, depois pares mistos. Exercitar consentimento, recuperação por reload, devolução de ferramentas e o ZIP instalado em pasta de teste.
2. No Forever, build e escalas anotados, comparar pelo menos 20 perguntas curtas e 20 multipart com o mesmo provedor e contexto habitual. Medir bytes de contexto e da pergunta, tempo visível e área da faixa, taxa e latência do ACK, publicação e leitura da resposta, reenvios, duplicatas, FPS e consumo de slots. A coleta anterior com contexto reduzido serve como referência.
3. Em uma sessão, trocar um item, aceitar uma missão e alterar o saldo com o chat ocioso. Conferir que a faixa permanece oculta. Perguntar pelos três dados, confirmar os valores no jogo e repetir a pergunta para verificar que os valores já confirmados não atravessam a tela novamente. Reiniciar a bridge e revogar equipamento para conferir recuperação e privacidade.
4. Atualizar AZ-005, AZ-010, AZ-012 e AZ-019 a AZ-022 com a comparação por cenário. Manter estes critérios abertos até observar a entrega real, a redução de exposição e a consistência dos dados.

### Resultado local e aceite no Forever

O perfil negociado pelo Go usa células de 2 × 2 pixels e pulsos de 400 ms. Um pacote sem confirmação pode voltar a aparecer. O número de fragmentos, os reenvios, a cadência da captura e os frames do jogo influenciam a exposição total. O modo de compatibilidade continua disponível para bridges anteriores e para o Node. A confirmação da resposta final é independente da confirmação da entrega.

A simulação cobre troca de personagem e reino, perda de ACK, reparo multipart com o mesmo ID, retirada de consentimento em uma conversa aberta e alterações simultâneas de equipamento, missões e dinheiro. O benchmark registra a exposição acumulada por pergunta, a área pintada e a origem do primeiro ACK. A medição de publicação chega até o início da escrita no arquivo lido pelo addon; o intervalo seguinte inclui a escrita desse arquivo e a espera pela leitura.

O [aplicador Windows desta versão](releases/client-candidate/context-pulse/Apply-Candidate.ps1) usa o [manifesto do candidato](releases/client-candidate/context-pulse/candidate.json) para verificar o cliente (`7c45f9426e26`) e o addon (`9e0b06658ecd`). A partir do PowerShell, fechar o Forever, sair do ícone AzerMind na bandeja e executar `& 'C:\projects\wow-addon\wow-ai\releases\client-candidate\context-pulse\Apply-Candidate.ps1'`. O script encontra a instalação configurada e inicia o companion ao terminar. O ensaio em instalação isolada no Windows PowerShell 5.1 verificou os ZIPs, o TOC, o reaproveitamento dos slots, a preservação da Inbox e configuração, atualização, segunda aplicação e rollback. O teste com as ferramentas de localização percorreu o addon extraído e o binário Go, confirmou referência sem valores na segunda pergunta e alteração de zona na terceira. Passaram os 383 testes Node/Lua e os 18 casos do decodificador Windows. Os testes Go e `go vet ./...` passaram no Windows.

**Roteiro curto para o jogador.** Em Config → Character, manter o compartilhamento habitual e habilitar os dados que serão conferidos. Iniciar `/azermind bench start`, enviar a mesma pergunta curta duas vezes e aguardar a resposta entre os envios. Com o chat ocioso, trocar uma peça e alterar o saldo ou aceitar uma missão. Perguntar o que está equipado, qual é o saldo ou se a missão está ativa. Repetir sem novas mudanças e encerrar com `/azermind bench stop`. Conferir os valores no jogo, a ausência de faixa durante as mudanças ociosas, o ACK explícito e a exposição acumulada. A troca real de personagem continua opcional até haver um alt para o ensaio.

**Primeira coleta do perfil compacto no Forever.** Quatro perguntas de 86 B receberam ACK explícito e resposta final. Cada pergunta produziu um único pulso, com máximo observado de 404 ms. O jogador confirmou que o saldo informado após a venda bateu com a mochila. Ficou em aberto se a faixa apareceu durante a venda ou ao enviar a pergunta. O relatório registrou 12 aparições de contexto sem distinguir esses momentos. A série ampliada e a recuperação por reload continuam abertas.

**Preparação da série ampliada.** O simulador carregou o addon instalado e registrou perguntas de 14 B e 3.044 B pelo mesmo fluxo de envio. Passaram os 13 testes de benchmark e multipart. O jogador concluiu a série curta no Forever com 25 envios em 300,9 s. A meta de exposição p95 de até 500 ms foi atingida (406 ms). Os 25 pedidos receberam recibo (p95 606 ms) e resposta final via leitura agendada. O jogador também concluiu a série multipart com 21 pedidos e respostas em 287,7 s. A faixa teve três pulsos no p50 e p95, exposição p95 de 1.226 ms e ACK p95 de 1.630 ms. Houve uma aparição de contexto cuja causa e momento o relatório não identifica. Seguem pendentes as duas coletas de recuperação.

**Compra com o chat ocioso, validada no Forever.** Em uma coleta isolada de 14,2 s no build 71139, o jogador testou a compra sem enviar perguntas. O addon registrou zero aparições da faixa em todas as categorias e zero slots de resposta consumidos.

**Cópia manual em toda a interface — implementado, pendente de validação no jogo.** O jogador observou o aviso de ação bloqueada ao copiar uma mensagem no Forever. O candidato `2cf64835d80b` remove a tentativa de escrita na área de transferência. Ações de cópia em mensagens, benchmark, catálogos, links, créditos e resumos abrem a caixa com o texto selecionado para Ctrl+C (Command+C no Mac). Prévias continuam disponíveis para leitura e o botão Select all seleciona o texto da caixa. No Forever, usar Copy em uma resposta, pressionar Ctrl+C, colar no Bloco de Notas e fechar pelo X. Repetir com o relatório de /azermind bench stop e fechar com Esc.

## 21. Reputação e requisitos de missão (AZ-019, AZ-021, AZ-024 e AZ-026)

**Implementado, pendente de validação no jogo.** O índice compartilhado contém os requisitos de reputação registrados em 306 das 5.233 missões do snapshot Forever. A busca informa a facção e os pontos mínimos (inclusivos) ou máximos (exclusivos). Em Quests, o tooltip compara o requisito com os pontos que o cliente consegue ler. Ao anexar uma missão ao chat, o texto inclui os requisitos públicos. Para permitir a consulta dos pontos pessoais pela IA, habilitar **Config → Character → Faction reputation** e salvar. Pontuação zero é uma leitura válida. Dados ausentes, antigos ou sem permissão não fundamentam a comparação.

**Aceite local.** O instalador de QA em `releases/client-candidate/reputation` combina o cliente `7bf8a55b24aa` e o addon `fff5d7c87806`. O teste com o ZIP e o executável Windows consultou a missão 1036 (*Avast Ye, Scallywag*), observou uma facção a 50 pontos do mínimo, simulou ganho até o limite e consultou novamente. Também verificou a outra facção sem leitura e a revogação da permissão. Foram usadas leituras simuladas do WoW.

**Aceite no Forever.** Habilitar o compartilhamento e perguntar “Tenho a reputação necessária para [nome da missão]? Qual facção exige e quantos pontos faltam?”. Conferir a resposta com a aba de reputação do personagem e com o item da missão no catálogo local. Para uma missão com outros pré-requisitos, a resposta deve distinguir o requisito de reputação da disponibilidade geral.

**Going Home no Forever.** Nas capturas do jogador, o Codex pediu a missão quando a identificação era ambígua. Com Going Home identificada, informou 2.000 pontos com Gelkis, requisito de Honrado e diferença de 7.000. A comparação independente com a aba de reputação continua pendente.

## 22. Autocomplete de itens e missões no chat (AZ-035 e AZ-036)

**Implementado, pendente de validação no jogo.** No início de uma palavra, `/` sugere missões rastreadas ou ativas e peças equipadas ou nas bolsas. Digitar parte do nome inclui resultados do catálogo local. `/quest` e `/item` filtram a busca. As setas navegam pelas sugestões, Enter, Tab ou clique insere o link no cursor e Esc fecha a lista. Com a lista fechada, Enter envia a pergunta. Shift+Enter insere uma linha. A seleção de uma peça própria preserva seu link com modificadores.

**Aceite local.** Passaram os 397 testes da suíte, incluindo seis de autocomplete. Com o addon extraído do pacote `autocomplete` (`5f566c0e5607`), o simulador carregou o catálogo distribuído, inseriu *Avast Ye, Scallywag* e *Taurajo Headband* no mesmo rascunho e verificou os IDs 1036 e 279391 no texto enviado por Enter.

**Aceite no Forever.** Digitar `Tenho reputação para /quest avast`, escolher a missão com Tab e conferir o link. Em outra pergunta, buscar uma peça com `/item`, escolher com as setas ou o mouse e inserir um segundo link no meio da frase. Conferir a posição do menu na escala usada, o cursor, o sufixo da peça e a fluidez da primeira busca no catálogo.

**Reteste de Twisted Evils.** A busca com a frase do jogador, `Tenho reputacao pra /quest Twisted`, abriu o menu e inseriu a missão 7028 no simulador com o ZIP distribuído. A instalação do Forever configurada no companion ainda continha o TOC antigo e não continha `Autocomplete.lua` nem `AutocompleteSearch.lua`. O aceite no jogo segue pendente da aplicação do candidato nessa instalação.

**Menu carregado, sem sugestões visíveis.** O jogador confirmou no Forever que a consulta direta por `Twist` retornou quatro resultados. No simulador, notificações de cursor a 120 Hz adiavam indefinidamente a busca da interface. O candidato `e7065555b71f` mantém uma atualização pendente durante essas notificações e desenha a lista na camada de diálogo. Os sete testes de autocomplete passaram com o addon extraído do ZIP, incluindo seleção de Twisted Evils (7028) com Tab sob esse fluxo de eventos. Pendente no jogo: atualizar `Autocomplete.lua`, usar `/reload`, digitar `/quest Twist` e inserir a missão com Tab.

**Seleção no autocomplete.** O jogador confirmou no Forever que a lista aparece. A captura mostrou um link de missão claro sobre o pergaminho. O candidato `72fb091dc90a` aplica a paleta escura do chat aos links inseridos, destaca a linha ativa, trata as setas no campo e preserva a posição de inserção durante um clique que tira o foco. O primeiro Enter aceita a sugestão e o segundo envia a pergunta. Passaram os 401 testes da suíte e o teste de ida e volta do codec. Os dez testes de autocomplete também passaram com o ZIP extraído. Pendente no jogo: buscar `/quest Twist`, usar ↓ e Enter, verificar o contraste do link, selecionar um segundo link com o mouse e enviar a pergunta completa.

O jogador confirmou o funcionamento do autocomplete no Forever após testar o candidato com as correções de seleção e contraste.

### Compartilhamento inicial do personagem

Implementado, pendente de validação no jogo. No primeiro uso, o addon ativa o compartilhamento automático, marca todas as categorias e seleciona bolsas em Full. Como versões anteriores gravavam o padrão básico e uma escolha manual de Basic da mesma forma, perfis com preferências salvas conservam a configuração anterior. Para ativar tudo em um perfil existente, marcar Enable automatic sharing, escolher All available e salvar.

Passaram os 402 testes da suíte e o teste de ida e volta do codec. O simulador carregou o addon extraído do candidato `f5e2c347d32f` e verificou o primeiro login, os três presets e a preservação das escolhas salvas. No Forever, abrir Config > Character, desmarcar uma categoria, escolher bolsas em Off, salvar e usar /reload. Reabrir o painel e conferir as escolhas.
