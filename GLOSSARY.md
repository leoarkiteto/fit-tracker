# Glossário

Linguagem do domínio do FitTracker. Cada termo traz, entre parênteses, o nome usado no código.

## Treino e execução

**Treino** (Workout)
O plano: exercícios com séries, repetições, carga e descanso planejados, para certos dias da semana. Pode ser editado ou excluído a qualquer momento. Editar o Treino preserva a identidade dos exercícios que continuam nele, mesmo renomeados, para que o histórico e a Progressão de carga continuem ligados a eles.
_Evitar_: "ficha" quando se fala de uma ocorrência realizada.

**Execução de treino** (Completed Workout)
Uma ocorrência de um Treino feita em uma data, completa ou parcial: as Séries executadas, os Exercícios pulados, a duração e o Feedback do treino. Depois de finalizada, é imutável e continua existindo mesmo que o Treino seja editado ou excluído.
_Evitar_: "treino concluído" (sugere que tudo foi feito), "sessão" (reservado para a Sessão em andamento).

**Série executada** (Set Log)
Uma série que o usuário de fato fez: as repetições e a carga realizadas, ao lado das que estavam planejadas para ela (uma série extra não tem valores planejados). Pode marcar que foi até a falha. Depois de registrada, não muda quando o treino é editado ou excluído.
_Evitar_: "série concluída" para falar do registro, "set".

**Série extra** (Extra Set)
Série executada além das planejadas para o exercício.

**Até a falha** (To Failure)
Marca de uma Série executada em que o usuário não conseguiria fazer mais nenhuma repetição com boa execução.

**Exercício pulado** (Skipped Exercise)
Exercício do treino em que o usuário não fez nenhuma série antes de finalizar. Ele fica registrado como pulado, não some do histórico.

**Feedback do treino** (Workout Feedback)
Avaliação subjetiva do treino inteiro, dada pelo usuário ao finalizá-lo: leve, ok ou pesado. Fala da sensação, não da carga.
_Evitar_: "RPE" (escala de esforço por série, que o FitTracker ainda não usa), "nota".

**Esforço do exercício** (Exercise Effort)
Avaliação do usuário sobre a carga de um exercício com carga, dada logo depois da última série planejada: fácil, moderado ou difícil. É opcional e fala da carga daquele exercício, não do treino inteiro; não substitui o Feedback do treino.
_Evitar_: "feedback do exercício" (confunde com o Feedback do treino), "RPE".

## Progressão de carga

**Progressão de carga** (Load Progression)
Ajuste gradual da carga planejada de um exercício de um Treino, a partir das Execuções desse exercício e do Esforço do exercício. Acontece por Sugestões de carga que o usuário aceita ou recusa; o FitTracker nunca muda o Treino sozinho.

**Série cumprida** (Met Set)
Série planejada que foi executada com pelo menos as repetições e pelo menos a carga planejadas. Séries extras nunca contam.
_Evitar_: "série concluída" (qualquer série registrada).

**Passo de carga** (Load Step)
Quanto uma Sugestão de carga sobe ou desce: 2,5 kg para exercícios de membros superiores e abdômen, 5 kg para pernas e glúteos.
_Evitar_: "incremento" quando se fala de redução.

**Sugestão de carga** (Load Suggestion)
Proposta de subir ou descer um Passo de carga na carga planejada de um exercício de um Treino, gerada ao finalizar uma Execução, com o motivo. Fica pendente até o usuário aceitar (a carga planejada do Treino muda) ou recusar (nada muda). É descartada quando uma Execução mais nova gera outra sugestão para o mesmo exercício, ou quando a carga, as séries ou as repetições desse exercício são editadas, ou quando ele é excluído. Manter a carga não gera Sugestão de carga.
_Evitar_: "recomendação", "meta".

**Sessão em andamento** (Active Session)
Treino que o usuário começou e ainda não finalizou nem descartou. Sobrevive a fechar o app e pode ser retomada; guarda a forma do Treino no momento em que começou. Finalizá-la gera uma Execução de treino; descartá-la não deixa registro.
_Evitar_: "treino aberto".

## Conta e acesso

**Recuperação de senha** (Password Recovery)
Processo pelo qual uma pessoa que esqueceu a senha prova que é dona do e-mail da conta e define uma nova senha, sem estar logada. É diferente da **Troca de senha**.
_Evitar_: "reset de conta", "esqueci a conta".

**Troca de senha** (Change Password)
Substituição da senha por alguém já logado, que informa a senha atual. Não faz parte da Recuperação de senha.

**Pedido de redefinição** (Password Reset Request)
Solicitação, feita a partir do e-mail, para iniciar a Recuperação de senha. A resposta é sempre a mesma, exista ou não uma conta com aquele e-mail.

**Código de redefinição** (Password Reset Code)
Código de 6 dígitos enviado ao e-mail da conta, que prova a posse do e-mail. Vale por 15 minutos, pode ser usado uma única vez e deixa de valer após 5 tentativas erradas ou quando um novo Código de redefinição é emitido para a mesma conta.
_Evitar_: "token", "senha temporária".

**Intervalo de reenvio** (Resend Cooldown)
Tempo mínimo de 60 segundos entre dois Pedidos de redefinição para o mesmo e-mail. Um pedido feito dentro do intervalo não gera um novo Código de redefinição; o anterior continua valendo.

**Login social** (Social Sign-In)
Entrar no FitTracker com uma conta pessoal de um Provedor de identidade, em vez de e-mail e senha. Na primeira vez, cria a conta ou a vincula a uma conta existente com o mesmo E-mail verificado; nas seguintes, a pessoa é reconhecida pela Identidade vinculada, e o e-mail do provedor não altera a conta.
_Evitar_: "SSO" (reservado para login único corporativo, que o FitTracker não oferece).

**Provedor de identidade** (Identity Provider)
Serviço externo que atesta quem a pessoa é, para que ela entre no FitTracker sem digitar a senha do FitTracker. Hoje: Google e GitHub. O provedor só prova a identidade; a sessão continua sendo do FitTracker.

**Identidade vinculada** (Linked Identity)
Associação permanente entre uma conta do FitTracker e uma conta em um Provedor de identidade, identificada pelo provedor e pelo identificador que ele dá à pessoa. Cada conta de provedor pertence a no máximo uma conta do FitTracker; uma conta do FitTracker pode ter várias Identidades vinculadas.

**E-mail verificado** (Verified Email)
E-mail que o Provedor de identidade afirma pertencer à pessoa. Só um E-mail verificado permite criar uma conta ou vincular uma Identidade a uma conta existente.
_Evitar_: "e-mail confirmado" quando a confirmação foi feita pelo FitTracker.

**Conta sem senha** (Password-less Account)
Conta sem senha do FitTracker: criada pelo Login social, ou que perdeu a senha ao ser vinculada automaticamente a uma Identidade. Só entra pelo provedor, até definir uma senha pela Recuperação de senha. A Troca de senha não se aplica a ela.
