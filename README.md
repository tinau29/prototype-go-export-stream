# Prototype for export streaming using a microservices architecture based on Golang.

## running
```
# running all service
docker-compose up -d

# running service micro-core
doker-compose exec micro-core go run .

# running service micro-middleware
docker-compose exec micro-middleware go run .

# running service micro-filegen
docker-compose exec micro-filegen go run .
```

## Test download file 

```
# open web browser 
http://localhost:8080

```


