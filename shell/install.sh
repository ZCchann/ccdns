#!/bin/bash

function install_docker() {
  echo "安装docker"
  yum update -y

  yum remove docker docker-common docker-selinux docker-engine -y
  yum install -y yum-utils device-mapper-persistent-data lvm2
  yum-config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo
  # 默认安装最新的稳定版
  yum install docker-ce -y

  systemctl start docker
  systemctl enable docker
}

function copy_file() {
  mkdir -p /data/dns-docker
  cp -r ./docker/* /data/dns-docker

}
function install_clickhouse() {
  echo "开始部署clickhouse..."
  cd /data/dns-docker/clickhouse
  docker compose up -d
}

function install_node-exporter() {
  echo "开始部署node-exporter..."
  cd /data/dns-docker/node-exporter
  docker compose up -d
}

function install_mysqld-exporter() {
  echo "开始部署mysqld-exporter..."
  cd /data/dns-docker/mysqld-exporter
  docker compose up -d
}

function install_prometheus() {
  echo "开始部署prometheus..."
  cd /data/dns-docker/prometheus
  mkdir -p data
  #普米docker需要目录有权限 否则启动会报错
  chmod -R 777 data
  docker compose up -d
}

install_docker
copy_file
install_clickhouse
install_prometheus
install_node-exporter
install_mysqld-exporter

echo "部署完成"
echo "请根据需求 手动部署mariaDB"
echo "部署路径: /data/dns-docker/mariadb-master或/data/dns-docker/mariadb-slave"
