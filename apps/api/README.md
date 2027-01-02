# FitTracker API (Go Migration)

Este é o backend do FitTracker migrado para Go utilizando a **Standard Library** o máximo possível.

## Requisitos
- Go 1.26.2 ou superior
- Ollama (opcional, para IA)
- Variável de ambiente `JWT_SECRET` (obrigatória: o servidor não inicia sem ela)

## Como rodar
1. A partir da raiz do repositório, entre no diretório: `cd apps/api`
2. Exporte o segredo: `export JWT_SECRET=my-secret`
3. Rode o servidor: `go run ./cmd/api`

O servidor iniciará na porta `:5000`, a menos que `API_PORT` defina outra.

### Como mudar a porta
No macOS, o Receptor AirPlay ocupa a porta 5000, e o servidor sai com `address already in use`. Desligue o
Receptor AirPlay ou escolha outra porta com estas duas variáveis:

| Variável | Lida por | Efeito |
|----------|----------|--------|
| `API_PORT` | API | Porta em que a API escuta, de 1 a 65535. Com um valor inválido, o servidor não inicia. |
| `EXPO_PUBLIC_API_PORT` | App mobile | Porta da URL da API que o app usa em desenvolvimento. Não muda a URL de produção. |

Sem valor, ou vazias, as duas usam a porta `5000`. Elas são independentes, então use o mesmo valor nas duas:

- No terminal da API: `export API_PORT=5050`
- No terminal do app: `export EXPO_PUBLIC_API_PORT=5050`

Reinicie a API e o servidor do app depois de mudar as variáveis.

## Testes
Em `apps/api`, `go test ./...` roda os testes de caso de uso de cada slice. Eles não usam HTTP nem banco: cada
teste injeta os dublês em memória de `internal/<slice>/mock`.

## Arquitetura

O backend segue **vertical slice architecture**: cada feature é um pacote em `internal/` que reúne
todas as suas camadas, do domínio ao acesso a dados.

```
apps/api/
├── cmd/api/main.go        # composition root: monta banco, signer e routers
├── pkg/                   # infraestrutura compartilhada
│   ├── apperror/          # erro de domínio + status HTTP
│   ├── auth/              # bcrypt + JWT
│   ├── database/          # conexão SQLite e schema
│   └── httpx/             # guarda de autenticação, body limit, JSON, CORS
└── internal/
    ├── user/              # registro, login, /me, troca de senha
    ├── profile/           # perfil do usuário
    ├── workout/           # treinos e exercícios
    ├── completedworkout/  # histórico e estatísticas
    ├── loadprogression/   # sugestões de carga: pendentes, aplicadas, aceitar, rejeitar
    ├── bioimpedance/      # bioimpedância
    ├── water/             # consumo de água
    └── aiplanning/        # planejamento com Ollama
```

Cada slice tem sempre o mesmo formato:

| Arquivo | Papel |
|---------|-------|
| `<slice>.go` | entidade + erros de domínio |
| `port.go` | interfaces de repositório/serviços externos (ports) |
| `service/` | casos de uso — um arquivo por caso de uso |
| `handler/` | HTTP — `handler.go` com `Router(mux, signer, svc)` e um arquivo por caso de uso |
| `infrastructure/` | implementação SQLite dos ports |
| `mock/` | dublês em memória usados pelos testes |

O `service` depende apenas do domínio e dos ports, então é testável sem HTTP e sem banco.

## Diferenças da Versão C#
- **Performance:** Binário nativo e leve.
- **Simplicidade:** Sem frameworks pesados, usando o `http.ServeMux` nativo.
- **Banco de Dados:** SQLite via `database/sql` (driver puro Go).
- **IA:** Chamadas diretas para a API do Ollama.
