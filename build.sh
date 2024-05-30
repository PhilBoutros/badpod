eval $(minikube -p minikube docker-env)
kubectl delete -f ./badpod.yaml
docker image prune -f
docker buildx build -t badpod:v1 . 
kubectl apply -f ./badpod.yaml
