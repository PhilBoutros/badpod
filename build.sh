set -e
#eval $(minikube -p minikube docker-env)
kubectl delete -f ./badpod.yaml || true
docker image prune -f
docker buildx build --progress plain -t badpod:v1 . 
docker image save -o image.tar badpod:v1
minikube image load  image.tar
kubectl apply -f ./badpod.yaml
