# Auditoria de UX por personas — AzerMind

Data: 2026-11-30. Escopo: `index.html`, nove seções da landing, prévia da captura, downloads/estados, FAQ, footer e todas as seções de `guides.html` (addon, Windows, macOS, Linux, agentes, primeira conversa, ajuda e avançado).

**Resultado: base visual coerente; publicação ainda bloqueada pela distribuição. Há 1 CRITICAL, 9 WARN e 3 NOTE.** A severidade expressa impacto previsto na jornada, não incidência medida. Não há entrevistas, taxas de abandono ou avaliação estatística.

## Método e limites

- Três personas sintéticas: Lia (iniciante/celular/Windows), Rafael (veterano/Mac), Alex (Linux/teclado). Critérios e matriz em `../docs/personas/website-visitors.md` e `../docs/personas/AUDIT.md`.
- Revisão atual de HTML, CSS, traduções, detecção de sistema, seleção de pacotes e documentação. O produto é estático, sem login, contas, tenants ou modo claro alternativo anunciado.
- **12 testes Node passaram nesta rodada**: detecção desktop/mobile, arquitetura, arquivos inválidos, seleção real/simulada de pacotes, estados de erro/vazio, separação Estável/Beta, traduções e links/âncoras locais. Os casos positivos usam fixtures, não downloads publicados.
- Consulta pública atual a `https://api.github.com/repos/mateusmaaia/AzerMind-wow/releases?per_page=30`: **0 releases**. `distribution.js` continua com `curseForgeURL: null`. Servidor local respondeu HTTP 200.
- **Rodada visual retomada e executada em 2026-11-30:** após autorização do usuário, o navegador integrado voltou a estar disponível. Landing, guias e controles foram percorridos nele. A janela privada de Gmail não foi inspecionada. A limitação inicial não impede mais esta cobertura do website.
- **Evidências novas:** `qa/audit-2026-11-30/hero-desktop.jpg`, `downloads-mobile.jpg`, `downloads-desktop.jpg`, `demo-desktop.jpg`, `landing-full.jpg`, `guides-full.jpg`, `guides-desktop.jpg`, `guides-mobile.jpg` e `live-browser.json`. Os arquivos antigos de 27/11 continuam históricos. As larguras 375, 768 e 1280 px foram verificadas em PT/EN/ES nas duas páginas, sem rolagem horizontal da página. Contraste por pixels, zoom 200%, leitor de tela, touch real e desempenho não foram medidos.
- Não foi atribuída certificação de acessibilidade ou nota de desempenho. A verificação de controles por teclado cobre os percursos descritos, sem afirmar equivalência a um teste com leitor de tela ou toda a ordem de foco.

## Jornadas e resultado

| Persona | Objetivo | Resultado constatado / atrito previsto |
|---|---|---|
| Lia | Entender, escolher arquivo, instalar sem programar | A proposta e os três passos existem. Falta ajuda contextual para arquitetura e escolha de agente. A instalação termina nos downloads indisponíveis. |
| Rafael | Ver o addon funcionando e confirmar suporte Apple Silicon | A captura é real; “Ver em ação” leva a outra captura. A promessa dos três sistemas é mais forte que as evidências dos guias. Sem Client público. |
| Alex | Conferir Linux, privacidade e recuperação de falha | Guia cita X11 e há controle de movimento. Faltam fluxo explícito dos dados, retry e delimitação simples de suporte. Sem Client público. |

## CRITICAL — requisito conhecido de lançamento

### C01 — Ainda não é possível completar a instalação pública

- Personas: todas. Categoria: conversão/distribuição. **Pendência planejada, não regressão de UX.**
- Evidência atual: `distribution.js:2` contém URL nula; API pública retornou 0 releases. `index.html:143-152` depende das duas distribuições; `script.js:50-78` mantém downloads indisponíveis corretamente.
- Impacto: os CTAs atraem o jogador para uma jornada que não pode terminar. Desabilitar os links é a decisão correta enquanto não há arquivos reais.
- Correção: publicar/configurar a página oficial do CurseForge, publicar pacotes reais, confirmar nomes reconhecidos pelo seletor e realizar instalação/primeira resposta em cada combinação suportada. Não substituir Client por ZIP de fonte.
- Aceite: nova instalação numa máquina limpa, addon habilitado, agente preparado, Client conectado e primeira resposta recebida. Verificação em Windows, macOS e Linux, restrita às combinações efetivamente anunciadas.

## WARN — atritos concretos e lacunas de confiança

### W01 — A escolha de processador é uma barreira para o iniciante

- Personas: Lia, Alex. Arquivos: `index.html:147-148`, `guides.html:52-64`.
- Evidência: “Universal / escolher”, “Intel / AMD (x64)” e “Apple Silicon / ARM64”. O mesmo rótulo Apple aparece quando Linux ou Windows estão selecionados. Sem escolha de arquitetura, um pacote apenas x64 não habilita download; isso é seguro, mas exige conhecimento adicional.
- Correção: manter a escolha explícita quando não houver certeza, acrescentar “Como descubro meu processador?” junto do campo e adaptar os rótulos por SO. Não inferir CPU física do user-agent.
- Aceite: um usuário consegue descobrir sua arquitetura sem abandonar o fluxo; ARM64 não é descrito como exclusivamente Apple.

### W02 — A compatibilidade anunciada supera a validação documentada

- Personas: Rafael, Alex. Arquivos: `index.html:63`, `index.html:158-161`, `guides.html:36`, `guides.html:69-81`.
- Evidência: hero anuncia Client para os três sistemas; guias reconhecem validação pendente no Mac e em Wayland. A existência de captura ou código para um sistema não prova instalação funcional.
- Correção: matriz curta de plataforma/arquitetura/ambiente gráfico/versão do jogo, com “validado”, “experimental” ou “planejado”, baseada em ensaios reais. Usar só os itens validados na promessa de lançamento.
- Aceite: landing, downloads e guias descrevem o mesmo nível de suporte.

### W03 — Os guias ainda delegam o passo principal ao pacote

- Personas: Lia, Rafael. Arquivos: `guides.html:53-66`.
- Evidência: “conforme as instruções que acompanharem a versão” e “conclua a preparação descrita no pacote”. O aviso de pré-lançamento é honesto, mas ainda não constitui um tutorial final de instalação.
- Correção: depois de fechar a distribuição, registrar um percurso real para cada sistema: arquivo baixado, extração/instalação, seleção da instalação do jogo se necessária, primeiro início, agente, estado conectado e atualização. Acrescentar capturas reais do Client.
- Aceite: alguém segue apenas a página e conclui a instalação. Não inventar telas antes de existirem.

### W04 — “Ver em ação” não entrega uma demonstração em ação

- Personas: Lia, Rafael. Arquivos: `index.html:64`, `index.html:100-105`.
- Evidência: CTA leva à seção de demonstração, cuja mídia é a mesma captura estática do hero. Não há vídeo nem demonstração interativa funcionando.
- Correção: clipe curto de pergunta → contexto compartilhado → resposta no jogo, com controles e legendas. Alternativamente, mudar provisoriamente o CTA para “Conhecer a interface”. Não usar conversa fictícia como evidência real.
- Aceite: o conteúdo corresponde ao que o botão promete e funciona sem autoplay obrigatório.

### W05 — O pré-requisito mais difícil aparece tarde e sem orientação de escolha

- Persona: Lia. Arquivos: `index.html:128`, `index.html:171`, `index.html:205`, `guides.html:85-103`.
- Evidência: “agente de IA instalado e autenticado”, cinco provedores e possíveis custos externos. O guia explica CLI, mas a pessoa ainda precisa decidir e descobrir o que sua conta oferece.
- Correção: perto da instalação, uma explicação curta de que addon/Client são uma parte e acesso ao provedor é outra. Oferecer um percurso “já tenho agente / ainda não tenho”, com critérios simples para escolher, sem prometer plano gratuito ou compatibilidade não confirmada.
- Aceite: antes do download, o jogador sabe o que precisa preparar e onde podem existir custos.

### W06 — Falha de consulta pede nova tentativa sem oferecer retry

- Personas: todas. Arquivos: `script.js:71`, `script.js:97-128`.
- Evidência: mensagem “Tente novamente ou veja as releases”; há link para releases, porém não há controle de recarregar a consulta. A função de fetch é iniciada no carregamento.
- Correção: botão “Tentar novamente” com estado ocupado e feedback localizado, preservando sistema/CPU/canal. Manter o caminho alternativo ao GitHub.
- Aceite: recuperação da API sem recarregar a página nem perder seleções; impedir pedidos duplicados durante carregamento.

### W07 — Textos de apoio pequenos prejudicam leitura no celular

- Personas: Lia, Alex. Arquivos: `grimoire.css:4-7`, `grimoire.css:56`, `grimoire.css:77`, `styles.css:17`.
- Evidência confirmada no browser a 375px: descrições de cards e hints em 12px; textos secundários dos pacotes em 10px. Captura atual `qa/audit-2026-11-30/downloads-mobile.jpg`. **Não é uma afirmação de reprovação WCAG por tamanho de fonte.**
- Correção: revisar corpo/hints em 14–16px, hierarquia e espaçamento, sem ampliar todos os elementos decorativos. Medir contraste real e testar zoom 200% e teclado em browser.
- Aceite: textos essenciais legíveis em 375px e com ampliação, sem truncamento; alvos/foco precisam de nova medição ao vivo.

### W08 — Controle de contexto não explica claramente o destino dos dados

- Persona: Alex. Arquivos: `index.html:110`, `index.html:208`, `guides.html:87-101`.
- Evidência: o site explica o que o usuário pode compartilhar e que não recebe senhas. Falta uma visão direta de que os dados escolhidos acompanham a mensagem ao agente e, conforme seu funcionamento, ao provedor configurado. “Site não recebe senhas” não resolve a dúvida sobre contexto.
- Correção: bloco curto “Como seus dados circulam”: jogo → Client local → agente/provedor escolhido; categorias configuráveis, anexos manuais e indicação de onde consultar as regras do provedor. Conferir a explicação com a implementação atual antes de publicar.
- Aceite: usuário identifica dados e destino sem ler código. Não é exigência de banner de cookies nem conclusão jurídica.

### W09 — Uma release mais nova de outro sistema pode ocultar uma anterior compatível

- Personas: Rafael, Alex. Arquivos: `script.js:50`, `downloads.js:40-55`.
- Evidência reproduzível pelo código: primeiro escolhe a release mais nova do canal; só depois procura pacote compatível. Se v2 tiver Windows e v1 tiver macOS, a seleção Mac vê indisponibilidade mesmo que exista v1 pública. Os testes atuais não cobrem essa política entre versões.
- Correção: decidir a política de produto: procurar a última release compatível por SO/CPU, com versão e data visíveis, ou mostrar explicitamente “sem pacote nesta versão” e oferecer versões anteriores. Não baixar versão antiga silenciosamente.
- Aceite: cenário misto v2 Windows/v1 Mac possui uma saída clara; canais estável/beta continuam separados.

## NOTE — acabamento de publicação

### N01 — SEO e compartilhamento dependem da URL final

- Personas: todas. Arquivo: `index.html:7-14`; metadados de `guides.html`.
- Evidência: há título, description e Open Graph básicos; a imagem OG usa caminho relativo; não há canonical/hreflang nem arte social dedicada no código inspecionado.
- Correção: depois de definir domínio, URLs absolutas de compartilhamento, imagem social, canonical e estratégia de idiomas consistente com query string. Confirmar indexação e preview no domínio publicado.
- Aceite: preview correto e URLs canônicas verificadas; não há necessidade de reescrever o site em framework.

### N02 — Marcas dos agentes e ornamentos ainda usam glifos genéricos

- Persona: Rafael. Arquivo: `index.html:191-195`.
- Evidência: marcas de fornecedores representadas por caracteres Unicode. Os seis ícones próprios já têm arte PixelLab consistente.
- Correção: usar marcas oficiais apropriadas para identificar provedores e reservar os ornamentos originais para AzerMind. Evitar inventar logos de fornecedores.
- Aceite: identificação clara e aparência consistente entre sistemas/fontes.

### N03 — Trocar idioma não atualiza o idioma na URL atual

- Personas: Rafael, Alex. Arquivo: `i18n.js`, função `apply`.
- Reprodução ao vivo: abrir `guides.html?lang=pt#macos`, selecionar ES. O conteúdo passa a `es-ES` e o link de retorno contém `lang=es`, mas a barra de endereço continua com `lang=pt`.
- Impacto: copiar a URL visível compartilha português apesar do conteúdo espanhol. A navegação interna preserva o idioma corretamente; o problema é a URL atual.
- Correção: sincronizar o parâmetro por `history.replaceState`, preservando hash e demais parâmetros, e testar reload/compartilhamento/voltar. Nenhuma alteração funcional foi aplicada nesta auditoria.
- Evidência: campo `localeShare` de `qa/audit-2026-11-30/live-browser.json`.

## Verificação prática complementar

- Prévia: Enter abre, foco vai ao botão de fechar, Escape fecha e devolve foco a `open-preview`.
- Menu mobile: Enter abre e a seleção de uma seção fecha o menu.
- Selects: foco com contorno visível de 2px; altura medida 46px em 375px de largura.
- FAQ e ajuda: disclosures abrem com Enter.
- Pausa manual: estado pressionado muda; partículas ficam pausadas e voltam a `running` ao retomar. A preferência de sistema reduced-motion não foi emulada.
- Idiomas: as seleções Linux/ARM64 persistem durante as trocas PT/EN/ES. Guias retornam à landing com idioma preservado.
- Demonstração: imagem estática confirmada, zero elementos de vídeo na seção. W04 permanece.
- Nenhuma imagem quebrada na inspeção inicial e nenhum erro de console capturado nos guias. Não houve tentativa de instalar pacotes, autenticar provedores ou executar o Client.
- FAQ aberto apresentou excedente local de aproximadamente 8px na área de summary, compatível com o ornamento de expansão rotacionado. Não houve overflow do documento; não foi tratado como texto cortado nem como falha crítica sem evidência adicional.

## O que já está bem resolvido

- Identidade de fantasia consistente, cenários aprovados e captura real preservados. Seis ícones próprios; assets somam aproximadamente 704 KiB no disco (não é medição de tráfego ou desempenho).
- Instalação separa addon e Client; fonte continua acessível como opção secundária.
- Pacotes incompatíveis e source ZIP não são oferecidos como Client. Manual de plataforma/CPU e canais estável/beta existem.
- EN/PT/ES, preservação de idioma por links locais, labels dos selects, HTML semântico, skip link, foco CSS e diálogo nativo estão implementados. A implementação não substitui uma avaliação real com leitor de tela.
- Movimento reduzido, pausa manual/persistente e pausa de animações fora de tela/aba existem no código.
- Guias distinguem o fluxo do jogador da instalação avançada; não fingem validação dos pacotes.

## Cobertura atual

| Superfície | Código/testes atuais | Navegação visual atual | Evidência visual anterior |
|---|---|---|---|
| Landing e seções | Revisadas | Percorridas em 30/11 | Capturas novas em `qa/audit-2026-11-30/` |
| Downloads/estados | 9 testes passaram | Seletores, vazio, Estável/Beta e foco conferidos | Desktop/mobile atuais |
| Guias/âncoras/idiomas | 3 testes passaram | Âncoras, ajuda, idiomas e retorno conferidos | Desktop/mobile atuais |
| Contraste, zoom, leitor de tela | Não medidos | Pendente | Não certificam conformidade |
| Instalação Client/jogo | Fora do teste de website | Pendente | Nenhuma prova nesta rodada |

## Ordem recomendada

1. **Fechar lançamento:** C01 + W02 + W03. Só considerar lançamento depois de comprovar a instalação e primeira resposta.
2. **Explicar e demonstrar:** W04 + W05 + W08. Maior ganho esperado de confiança e compreensão.
3. **Remover atritos:** W01 + W06 + W07 + W09. Testes adicionais para política de releases e retry.
4. **Concluir publicação:** N01 + N02 + N03. A rodada desktop 1280×720, celular 375×812, EN/PT/ES e controles de teclado foi executada. Ainda testar zoom, preferência de sistema reduced-motion, leitor de tela, contraste e desempenho. Nenhuma nota de Lighthouse foi inventada.

Nenhum arquivo funcional do site, addon ou Client foi alterado para corrigir achados durante esta auditoria. As mudanças desta rodada são os documentos de personas, relatório e evidência textual da auditoria.


## Estado após implementação local — 30/11/2026

Relatório original preservado como diagnóstico. Evidências e limites atualizados em [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md).

| Achado | Estado atual |
|---|---|
| C01 | Pendente: distribuição pública e instalação real por plataforma |
| W01 | Corrigido: ajuda e identificação de processadores |
| W02 | Corrigido na comunicação: matriz explícita; validação dos sistemas pendente |
| W03 | Pendente: instruções específicas dependem dos pacotes finais |
| W04 | Corrigido pelo fallback aprovado: conhecer a interface; vídeo real pendente |
| W05 | Corrigido: preparação, escolha e custos antes da instalação |
| W06 | Corrigido: retry com preservação de seleção e prevenção de duplicação |
| W07 | Corrigido: tamanho de texto essencial aumentado |
| W08 | Corrigido: fluxo dos dados e limites dos controles explicados |
| W09 | Corrigido: última versão compatível com identificação explícita |
| N01 | Preparação automatizada; domínio e revisão em produção pendentes |
| N02 | Identificação dos agentes por nomes; arte aprovada preservada |
| N03 | Corrigido: URL acompanha idioma, hash e parâmetros preservados |

Verificação final: 20 testes Node passaram. Navegador: duas páginas, três idiomas e três larguras sem overflow; estados da matriz traduzidos e URLs atualizadas. Consulta online por Node falhou por conexão nesta rodada: não confirma o estado atual das releases.
