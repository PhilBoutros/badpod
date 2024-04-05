& minikube -p minikube docker-env --shell powershell | Invoke-Expression
kubectl delete -f .\badpod.yaml
docker image prune -f
docker build -t badpod:v1 . 
kubectl apply -f .\badpod.yaml
