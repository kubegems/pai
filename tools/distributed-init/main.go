// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

/*
这个工具用于分布式训练时，自动注册节点信息，以及生成hostfile文件，同时阻塞等待所有节点注册完成
*/
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	HostfilePath = defaultEnv("HOSTFILE_PATH", "/distribution/hostfile")
	TargetCIDR   = defaultEnv("TARGET_CIDR", "0.0.0.0/0")
	VolcanoDir   = defaultEnv("VOLCANO_DIR", "/etc/volcano")
	MasterRole   = defaultEnv("MASTER_ROLE", "master")
)

// 定义允许写入的安全目录白名单
var allowedBaseDirs = []string{
	"/distribution",
	"/tmp",
	"/var/run",
}

func defaultEnv(key string, defaultV string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultV
}

func main() {
	bld := NewDistributedBuilder(TargetCIDR, &VolcanoRoleInfoConstructor{})
	serverCh := make(chan struct{}, 1)
	clientCh := make(chan struct{}, 1)
	go bld.Serv(serverCh)
	go bld.Send(clientCh)
	select {
	case <-serverCh:
		log.Println("server exit")
	case <-clientCh:
		log.Println("client exist")
	}
	log.Println("all exit in 5s")
	<-time.NewTimer(time.Second * 5).C
}

type DistributedBuilder struct {
	CIDR      string
	nodes     *Nodes
	localAddr string
	gpuCpunt  int
	hostname  string
}

func NewDistributedBuilder(cidr string, constructor RoleInfoConstructor) *DistributedBuilder {
	roles, err := constructor.Construct()
	if err != nil {
		return nil
	}
	log.Printf("roles: %v", roles)
	localIP, err := localIP(cidr)
	if err != nil {
		return nil
	}
	hname, err := os.Hostname()
	if err != nil {
		return nil
	}
	nodes := initNodesInfo(roles)
	log.Printf("local ip: %s, hostname: %s", localIP, hname)
	return &DistributedBuilder{
		CIDR:      cidr,
		nodes:     &nodes,
		localAddr: localIP,
		gpuCpunt:  gpuCount(),
		hostname:  hname,
	}
}

func (d *DistributedBuilder) Serv(serverCh chan struct{}) error {
	stopCh := make(chan struct{}, 1)
	go d.nodes.WatiAllRegisted(stopCh)

	registFunc := func(resp http.ResponseWriter, req *http.Request) {
		var node NodeInfo
		if err := json.NewDecoder(req.Body).Decode(&node); err != nil {
			http.Error(resp, err.Error(), http.StatusBadRequest)
			return
		}
		d.nodes.RegisterNode(node)
		d.nodes.WatiAllRegistedDone()
		bts, err := json.Marshal(d.nodes)
		if err != nil {
			http.Error(resp, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := resp.Write(bts); err != nil {
			http.Error(resp, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/reg", registFunc)
	srv := http.Server{
		Addr:    ":8080",
		Handler: mux,
	}
	go srv.ListenAndServe()
	log.Println("server start listen 8080")
	<-stopCh
	serverCh <- struct{}{}
	return srv.Shutdown(context.Background())
}

func (d *DistributedBuilder) Send(clientCh chan struct{}) error {
	<-time.NewTimer(time.Second * 10).C
	mynode := &NodeInfo{
		IP:       d.localAddr,
		GPUNum:   d.gpuCpunt,
		Hostname: d.hostname,
	}
	bts, _ := json.Marshal(mynode)
	body := bytes.NewBuffer(bts)
	log.Printf("send to %s", d.nodes.MasterAddr())
	log.Printf("myinfo  %s", bts)
	resp, err := http.Post("http://"+d.nodes.MasterAddr()+":8080/reg", "application/json", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	nodes := Nodes{}
	if err := json.NewDecoder(resp.Body).Decode(&nodes); err != nil {
		return err
	}
	nodes.genForDeepSpeed()
	clientCh <- struct{}{}
	return nil
}

func localIP(cidr string) (string, error) {
	var localIP string
	netInterfaces, err := net.Interfaces()
	if err != nil {
		return localIP, err
	}
	for i := 0; i < len(netInterfaces); i++ {
		if (netInterfaces[i].Flags & net.FlagUp) != 0 {
			addrs, _ := netInterfaces[i].Addrs()
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
					if ipNet.IP.To4() != nil && isTargetIP(ipNet.IP.String(), cidr) {
						return ipNet.IP.String(), nil
					}
				}
			}
		}
	}
	return localIP, nil
}

func isTargetIP(ip string, cidr string) bool {
	_, netv, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return netv.Contains(net.ParseIP(ip))
}

func gpuCount() int {
	v := os.Getenv("GPU_NUM")
	if v != "" {
		if count, err := strconv.Atoi(v); err != nil {
			return 0
		} else {
			return count
		}
	} else {
		allowedBins := []string{"/usr/bin/nvidia-smi", "/usr/local/bin/nvidia-smi"}
		var target string
		for _, bin := range allowedBins {
			if _, err := os.Stat(bin); err == nil {
				target = bin
				break
			}
		}
		if target == "" {
			return 0
		}
		// 明确参数，不拼接字符串
		cmd := exec.Command(target, "--list-gpus")
		// 清理环境变量，防止注入
		cmd.Env = []string{"PATH=/usr/bin:/usr/local/bin"}
		out, err := cmd.Output()
		if err != nil {
			return 0
		}
		return len(strings.Split(string(out), "\n")) - 1
		// target, err := exec.LookPath("nvidia-smi")
		// if err != nil {
		// 	return 0
		// }
		// cmd := exec.Command(target, "--list-gpus")
		// out, err := cmd.Output()
		// if err != nil {
		// 	return 0
		// }
		// return len(strings.Split(string(out), "\n")) - 1
	}
}

type RoleInfo struct {
	IsController bool     `json:"is_controller"`
	Role         string   `json:"role"`
	Replicas     int      `json:"replicas"`
	Addrs        []string `json:"addrs"`
}

type NodeInfo struct {
	Role     string `json:"role"`
	Hostname string `json:"hostname"`
	Addr     string `json:"addr"`
	IP       string `json:"ip"`
	Registed bool   `json:"registed"`
	GPUNum   int    `json:"gpu"`
}

type Nodes []NodeInfo

// 返回主节点地址
func (nodes Nodes) MasterAddr() string {
	for _, node := range nodes {
		println(node.Role)
		if node.Role == MasterRole {
			return node.Addr
		}
	}
	return nodes[0].Addr
}

func (nodes Nodes) RegisterNode(rnode NodeInfo) {
	for _, node := range nodes {
		if node.IP == rnode.IP {
			return
		}
	}
	for i, node := range nodes {
		if node.Hostname == rnode.Hostname {
			nodes[i].Registed = true
			nodes[i].IP = rnode.IP
			nodes[i].GPUNum = rnode.GPUNum
			break
		}
	}
}

func (nodes Nodes) AllRegisted() bool {
	for _, node := range nodes {
		if !node.Registed {
			return false
		}
	}
	return true
}

func (nodes Nodes) show() {
	log.Printf("===================================")
	for _, node := range nodes {
		line := fmt.Sprintf("|%-10s|%-25s|%-25s|%-15s|%v|%d", node.Role, node.Hostname, node.Addr, node.IP, node.Registed, node.GPUNum)
		log.Println(line)
	}
}

// validatePath 验证路径是否在允许的目录内
func validatePath(inputPath string) (string, error) {
	// 清理路径
	cleanPath := filepath.Clean(inputPath)
	// 转换为绝对路径
	absPath, err := filepath.Abs(cleanPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve path: %w", err)
	}
	// 检查路径是否在允许的目录白名单内
	for _, baseDir := range allowedBaseDirs {
		absBase, err := filepath.Abs(baseDir)
		if err != nil {
			continue
		}
		// 确保路径在允许的基础目录下
		if strings.HasPrefix(absPath, absBase+string(filepath.Separator)) || absPath == absBase {
			return absPath, nil
		}
	}
	return "", fmt.Errorf("path %s is not in allowed directories", absPath)
}

// 生成hostfile文件，用于deepseed
func (nodes Nodes) genForDeepSpeed() {
	lines := []string{}
	for _, node := range nodes {
		lines = append(lines, fmt.Sprintf("%s\tslots=%d", node.IP, node.GPUNum))
	}

	// 验证并清理路径
	safePath, err := validatePath(HostfilePath)
	if err != nil {
		log.Printf("invalid hostfile path: %v", err)
		return
	}

	// 使用固定的安全权限 0600，不允许外部指定
	const safeFileMode os.FileMode = 0600
	fd, err := os.OpenFile(safePath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, safeFileMode)
	if err != nil {
		log.Println(err.Error())
		return
	}
	defer fd.Close()
	_, err = fd.Write([]byte(strings.Join(lines, "\n")))
	if err != nil {
		log.Println(err.Error())
		return
	}
}

// WatiAllRegistedDone 阻塞等待所有节点注册完成
func (nodes Nodes) WatiAllRegistedDone() {
	tk := time.NewTicker(time.Second * 1)
	for range tk.C {
		if nodes.AllRegisted() {
			tk.Stop()
			return
		}
	}
}

// WatiAllRegisted 阻塞等待所有节点注册完成，同时打印节点信息
func (nodes Nodes) WatiAllRegisted(stopCh chan struct{}) {
	tk := time.NewTicker(time.Second * 1)
	for range tk.C {
		nodes.show()
		if nodes.AllRegisted() {
			tk.Stop()
			stopCh <- struct{}{}
			return
		}
	}
}

func initNodesInfo(rolesInfo []RoleInfo) Nodes {
	nodesInfo := Nodes{}
	for _, roleInfo := range rolesInfo {
		for _, addr := range roleInfo.Addrs {
			hostname := addr
			seps := strings.Split(addr, ".")
			if len(seps) > 0 {
				hostname = seps[0]
			}
			nodesInfo = append(nodesInfo, NodeInfo{
				Role:     roleInfo.Role,
				Hostname: hostname,
				Addr:     addr,
				Registed: false,
			})
		}
	}
	return nodesInfo
}

type RoleInfoConstructor interface {
	Construct() ([]RoleInfo, error)
}

type VolcanoRoleInfoConstructor struct{}

func (v *VolcanoRoleInfoConstructor) Construct() ([]RoleInfo, error) {
	fds, err := os.ReadDir(VolcanoDir)
	if err != nil {
		return nil, err
	}
	roles := []RoleInfo{}
	for _, fd := range fds {
		if fd.IsDir() {
			continue
		}
		if !strings.HasSuffix(fd.Name(), ".host") {
			continue
		}
		c, err := os.ReadFile(filepath.Join(VolcanoDir, fd.Name()))
		if err != nil {
			return nil, err
		}
		hosts := strings.Split(strings.Trim(string(c), "\n"), "\n")
		role := strings.TrimSuffix(fd.Name(), ".host")
		roles = append(roles, RoleInfo{
			IsController: role == MasterRole,
			Role:         role,
			Replicas:     len(hosts) - 1,
			Addrs:        hosts,
		})
	}
	return roles, nil
}

type MockRoleInfoConstructor struct{}

func (m *MockRoleInfoConstructor) Construct() ([]RoleInfo, error) {
	return []RoleInfo{
		{
			IsController: true,
			Role:         "master",
			Replicas:     1,
		},
		{
			IsController: false,
			Role:         "worker",
			Replicas:     1,
		},
	}, nil
}
