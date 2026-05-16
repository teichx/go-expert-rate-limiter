# go-expert-rate-limiter

Projeto desenvolvido para RULES.md

## Executando com Docker Compose

```bash
docker compose up --build
```

Aplicação disponível em `http://localhost:8080`.

## Executando os testes

Os testes são de integração e requerem Redis. Para rodar via Docker:

```bash
docker compose --profile test run --build --rm test
```

## Configuração

````bash
REDIS_ADDR=redis:6379                         # endereço do Redis (usando nome do serviço no Docker Compose)
REDIS_PASSWORD=                               # senha do redis (desnecessario localmente)
REDIS_DB=0                                    # número do banco Redis
RATE_LIMIT_IP=10                              # limite de requisições por IP
RATE_LIMIT_TOKEN=100                          # limite de requisições por token
BLOCK_DURATION_SECONDS=300                    # duração do bloqueio em segundos
TOKEN_LIMITS=high-limit:200,low-limit:5       # limites específicos por token
``

## Teste manual

```bash
# Requisição normal → 200
curl -i http://localhost:8080/

# Com token → usa limite do token
curl -i -H "API_KEY: teichx" http://localhost:8080/

# Forçar 429 (limite padrão por IP = 10 — execute 11+ vezes repetidamente)
for i in $(seq 1 12); do curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/; done

# Forçar 429 (limite do token = 100 — executa 105+ vezes repetidamente, as últimas 5 devem retornar 429)
for i in $(seq 1 105); do curl -i -H "API_KEY: teichx-token" -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/; done

# Forçar 429 (limite do token = 5 — executa 12 vezes repetidamente, as últimas 7 devem retornar 429)
for i in $(seq 1 12); do curl -i -H "API_KEY: low-limit" -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/; done

# Forçar 429 (limite do token = 120 — executa 130 vezes repetidamente, as últimas 10 devem retornar 429)
time for i in $(seq 1 130); do curl -i -H "API_KEY: high-limit" -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/; done
````

- Como o limite de request é por segundo, caso o shell não consiga fazer as requisições rápido o suficiente, pode ser abaixar os limites nas variaveis de ambiente para facilitar o teste. (E ao fazer isto, precisa derrubar o docker e subir novamente para pegar as novas variáveis de ambiente)
