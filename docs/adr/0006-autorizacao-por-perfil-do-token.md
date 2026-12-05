# 0006 — Autorização por perfil do token, com a verificação no guard

- Status: aceito
- Data: 2026-12-05

## Contexto

Cada token JWT carrega um único perfil (`profileId`). Várias rotas recebem o perfil na URL (`/api/profiles/{profileId}/...`) e outras (IA) o recebiam no corpo, o que permitia a um usuário autenticado agir sobre o perfil de outro. Era preciso decidir onde a posse do perfil é verificada, o que acontece quando a convenção é quebrada por engano e qual status responder.

## Decisão

- **Um perfil por token.** O perfil ativo é o do token, lido com `httpx.ProfileID(r)`.
- **A verificação de posse fica no guard** `httpx.RequireAuth`, com chave no wildcard `{profileId}`: se o valor da URL difere do perfil do token, a resposta é 403.
- **Falha fechada.** Se o padrão da rota está sob `/api/profiles/{` e a requisição não tem o valor `profileId` (wildcard com outro nome), o guard também responde 403. Um teste (`routes_convention_test.go`) lê todos os `handler.go` e falha se uma rota sob `/api/profiles/` não tiver `{profileId}` como primeiro wildcard ou não usar `httpx.RequireAuth`.
- **403, não 404**, para perfil de outro usuário; o 401 continua vindo primeiro, para token ausente ou inválido.
- **Nunca usar um id de perfil vindo do corpo ou da query.** Rotas fora do prefixo (como `/api/ai/planning/generate`) usam o perfil do token e ignoram campos como `userProfileId` enviados por clientes antigos.

## Opções consideradas

- **Verificar a posse em cada serviço:** descartada, porque depende de lembrar em cada caso de uso e uma omissão abre acesso.
- **Responder 404 para perfil alheio:** descartada; esconde a existência do perfil, mas confunde o cliente e não é necessário, já que os ids não são sensíveis.
- **Confiar só na convenção, sem teste:** descartada, porque um wildcard com outro nome desliga a verificação em silêncio.

## Consequências

- Uma rota nova sob `/api/profiles/` sem `{profileId}` ou sem `RequireAuth` quebra a suíte de testes.
- Clientes que enviam `userProfileId` no corpo continuam funcionando, mas o valor não tem efeito.
- Um token sem perfil não acessa rotas de perfil (403) e não gera nem aceita planos de IA (401).
