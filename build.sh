eval $(minikube -p minikube docker-env)
kubectl delete -f ./badpod.yaml
docker image prune -f
docker build -t badpod:v1 . 
kubectl apply -f ./badpod.yaml
