# Implementação do plano de auditoria — 30/11/2026

## Etapa 1 — implementada e validada

Ajuda de processador por sistema, ARM64 sem associação incorreta com Apple, retry sem perder seleção/canal, proteção contra consultas duplicadas, textos essenciais com 14px e idioma atualizado na URL sem perder fragmento ou outros parâmetros.

Validação: testes de downloads, recuperação de erro e URL/histórico; navegador confirmou o idioma na URL. Resultado final: 20 testes Node passaram.

## Etapa 2 — implementada e validada

Preparação da IA antes dos passos de instalação; caminhos para quem já tem ou ainda precisa escolher um agente; aviso de plano/créditos do provedor. Fluxo dos dados e distinção entre contexto automático e anexos manuais na landing e nos guias. Traduções PT/EN/ES.

Validação: cobertura de traduções/âncoras, leitura e abertura do disclosure de privacidade no navegador. Não houve autenticação ou cobrança real de provedores.

## Etapa 3 — alternativa prevista implementada; entrega real pendente

CTA alterado para “Conhecer a interface”, captura identificada corretamente e estrutura de vídeo com legendas preparada. A gravação somente é ativada por configuração explícita, verificada, com legendas nos três idiomas; erro do vídeo retorna à captura.

Não existe gravação real fornecida, nem pacote final validado para produzir instruções específicas de instalação. Guias continuam identificados como pré-lançamento. Não foram inventadas telas ou resultados de instalação.

## Etapa 4 — implementação local validada; lançamento pendente

- Matriz com seis combinações de sistema/processador e estado baseado em evidência registrada. Todas permanecem pendentes.
- Seleção da última release compatível no canal escolhido, mesmo quando a release mais recente só atende a outra plataforma; versão/data e aviso explícitos.
- Nomes dos agentes substituem os glifos que simulavam marcas. Arte e ícones aprovados preservados.
- Configuração central de distribuição, demonstração, domínio e evidências em `distribution.js`.
- Checagem de lançamento em `scripts/check-launch.cjs`; falhas de rede mantêm o resultado bloqueado.
- Preparação de canonical/og:url/og:image em `scripts/prepare-metadata.cjs`, condicionada ao domínio HTTPS real. Executada sem domínio: recusou corretamente e não alterou HTML.

Validação: 20 testes passaram; landing e guias em 375/768/1280 px nos três idiomas, sem overflow horizontal. Matriz traduziu os seis estados corretamente; sem erros de console nas observações finais. Evidências: `qa/implementation-2026-11-30/responsive.json` e `compatibility-mobile.png`. Primeira navegação encontrou cache antigo; nova rodada após reload confirmou os arquivos versionados atuais. Não é medição de desempenho ou certificação de acessibilidade.

## Portões externos que continuam abertos

1. Página oficial aprovada do CurseForge e URL exata.
2. Pacotes finais públicos do Client e instalação limpa com primeira resposta no jogo em Windows, macOS e Linux, nas arquiteturas anunciadas.
3. Instruções finais e capturas do fluxo desses pacotes; agente real autenticado.
4. Gravação real desse fluxo e legendas PT/EN/ES.
5. Domínio público definitivo, geração/revisão de metadados e conferência dos links publicados.

A consulta Node de releases nesta implementação falhou por conexão (`fetch failed`); zero releases retornadas não comprova ausência de releases. A auditoria anterior tinha observado lista vazia. Não foi realizado deploy, commit ou push.

## Comandos de verificação

Da raiz `wow-ai`:

```powershell
node --test website/scripts/downloads.test.cjs website/scripts/guides.test.cjs website/scripts/locale.test.cjs website/scripts/readiness.test.cjs
node website/scripts/check-launch.cjs --online
node website/scripts/prepare-metadata.cjs
```

O preflight consulta pacotes e configuração; não autentica evidências humanas nem substitui instalar/jogar. `validatedTargets` deve apontar para um registro público que detalhe versão do Client, SO, arquitetura, WoW/Wine quando aplicável, agente usado e resultado da primeira conversa. Só registrar aprovação após executar esse percurso.
