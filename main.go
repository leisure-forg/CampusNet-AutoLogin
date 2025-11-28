package main

import (
    "encoding/json"
    "fmt"
    "io"
    "log"
    "math/rand"
    "net"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "time"
)

// 配置结构体
type Config struct {
    UserAccount   string `json:"user_account"`
    UserPassword  string `json:"user_password"`
    CheckInterval int    `json:"check_interval"` // 秒
    AutoStart     bool   `json:"auto_start"`
    Operator      string `json:"operator"`
}

const (
	// 检测目标IP
	targetIP = "220.197.30.74"
	// 重连URL模板 - 现在使用占位符
	reconnectURLTemplate = "http://172.26.3.60:801/eportal/portal/login?callback=dr1003&login_method=1&user_account=%s&user_password=%s&wlan_user_ip=%s&wlan_user_ipv6=&wlan_user_mac=000000000000&wlan_ac_ip=&wlan_ac_name=&jsVersion=4.2.1&terminal_type=1&lang=zh-cn&v=%d&lang=zh"
	// 配置文件名
	configFileName = "campus_network_config.json"
)

// 全局变量
var (
	logFile *os.File
	config  Config
)

// 获取程序所在目录
func getExecutableDir() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(executable), nil
}

// 读取配置文件
func loadConfig() error {
    // 解析配置文件路径：
    // 1) 优先使用当前工作目录
    // 2) 找不到则回退到可执行文件所在目录（go build 生成的 exe）
    cwd, _ := os.Getwd()
    cwdPath := filepath.Join(cwd, configFileName)

    var configPath string
    if _, err := os.Stat(cwdPath); err == nil {
        configPath = cwdPath
    } else {
        execDir, err2 := getExecutableDir()
        if err2 != nil {
            return fmt.Errorf("获取程序目录失败: %v", err2)
        }
        execPath := filepath.Join(execDir, configFileName)
        if _, err := os.Stat(execPath); err == nil {
            configPath = execPath
        } else {
            return fmt.Errorf("配置文件不存在: %s 或 %s", cwdPath, execPath)
        }
    }
	
	// 读取配置文件
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %v", err)
	}
	
	// 解析JSON
	err = json.Unmarshal(data, &config)
	if err != nil {
		return fmt.Errorf("解析配置文件失败: %v", err)
	}
	
    logInfo(fmt.Sprintf("配置加载成功: 路径=%s, 账号=%s, 运营商=%s, 检测间隔=%d秒", configPath, config.UserAccount, config.Operator, config.CheckInterval))
    return nil
}

// 获取本机IP地址
func getLocalIP() (string, error) {
	// 连接到一个外部地址来获取本机的出口IP
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "", err
	}
	defer conn.Close()
	
	localAddr := conn.LocalAddr().(*net.UDPAddr)
	return localAddr.IP.String(), nil
}

// 日志记录函数
func logInfo(message string) {
	// 静默模式，只记录关键信息到文件
	if logFile != nil {
		log.SetOutput(logFile)
		log.Printf("[INFO] %s", message)
	}
}

func logError(message string) {
	// 错误信息始终记录
	if logFile != nil {
		log.SetOutput(logFile)
		log.Printf("[ERROR] %s", message)
	}
}

// 网络连接检测函数（通过TCP连接验证真实互联网连通性，避免校园网劫持）
func pingCheck(ip string) bool {
	logInfo(fmt.Sprintf("开始互联网连通性检测: %s", ip))

	// 使用TCP连接到外部知名服务器的特定端口来检测真实互联网连通性
	// 这些服务器和端口通常不会被校园网劫持
	testTargets := []struct {
		host string
		port string
		desc string
	}{
		{"8.8.8.8", "53", "Google DNS"},
		{"1.1.1.1", "53", "Cloudflare DNS"},
		{"208.67.222.222", "53", "OpenDNS"},
		{"114.114.114.114", "53", "114 DNS"},
	}

	successCount := 0
	for _, target := range testTargets {
		address := net.JoinHostPort(target.host, target.port)
		logInfo(fmt.Sprintf("尝试连接 %s (%s)", address, target.desc))

		// 设置连接超时时间
		conn, err := net.DialTimeout("tcp", address, 5*time.Second)
		if err != nil {
			logInfo(fmt.Sprintf("连接 %s 失败: %v", address, err))
			continue
		}

		// 立即关闭连接
		conn.Close()
		logInfo(fmt.Sprintf("连接 %s 成功", address))
		successCount++

		// 如果至少有2个目标连接成功，认为网络正常
		if successCount >= 2 {
			logInfo("互联网连通性检测成功（TCP连接）")
			return true
		}
	}

	logError(fmt.Sprintf("TCP连接检测失败，成功连接数量: %d/4", successCount))
	return false
}

// 生成随机v参数
func getRandomV() int {
    return rand.Intn(10001) + 5789 // 生成5789-15789的随机数
}

// 根据运营商生成 user_account 参数
// 规则：基础为 "%2C0%2C" + 学生账号；
// 移动追加 "@cmccyt"；电信追加 "@telecomyt"；联通追加 "@unicomyt"；校园网不追加。
func buildUserAccount(rawAccount string, operator string) string {
    base := "%2C0%2C" + rawAccount
    switch operator {
    case "cmcc":
        return base + "@cmccyt"
    case "telecom":
        return base + "@telecomyt"
    case "unicom":
        return base + "@unicomyt"
    case "campus":
        fallthrough
    default:
        return base
    }
}

// 网络重连函数
func reconnectNetwork() bool {
    logInfo("开始网络重连")

	// 获取本机IP
	localIP, err := getLocalIP()
	if err != nil {
		logError(fmt.Sprintf("获取本机IP失败: %v", err))
		return false
	}
	
	// 获取随机的v参数
	v := getRandomV()
	
    // 根据运营商生成 user_account 参数
    uaParam := buildUserAccount(config.UserAccount, config.Operator)
    // 构建URL，使用生成的 user_account、配置密码和本机IP
    url := fmt.Sprintf(reconnectURLTemplate, uaParam, config.UserPassword, localIP, v)

	logInfo(fmt.Sprintf("发送重连请求，v参数: %d", v))
	logInfo(fmt.Sprintf("本机IP: %s", localIP))
	logInfo(fmt.Sprintf("使用账号: %s", config.UserAccount))
    // 打印完整请求URL到日志文件
    logInfo(fmt.Sprintf("完整请求URL: %s", url))

	// 创建HTTP客户端，设置超时
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	// 创建请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		logError(fmt.Sprintf("创建请求失败: %v", err))
		return false
	}

	resp, err := client.Do(req)
	if err != nil {
		logError(fmt.Sprintf("重连请求失败: %v", err))
		return false
	}
	defer resp.Body.Close()

	// 读取响应内容
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logError(fmt.Sprintf("读取响应失败: %v", err))
		return false
	}

    logInfo(fmt.Sprintf("响应状态码: %d", resp.StatusCode))
    respStr := string(body)
    logInfo(fmt.Sprintf("响应内容: %s", respStr))

    if resp.StatusCode == 200 {
        // 认为成功的条件：返回内容包含 result":1 或 已经在线（说明已登录）
        if strings.Contains(respStr, "\"result\":1") || strings.Contains(respStr, "已经在线") {
            logInfo("重连或登录成功")
            return true
        }
        logError("请求返回成功状态码，但内容未表明登录成功")
        return false
    }
    logError(fmt.Sprintf("重连请求返回错误状态码: %d", resp.StatusCode))
    return false
}

// 主检测逻辑
func performCheck() {
    logInfo("=== 开始执行网络检测 ===")

	if pingCheck(targetIP) {
		logInfo("网络连接正常，无需重连")
	} else {
		logInfo("网络连接异常，尝试重连")
		if reconnectNetwork() {
			// 重连后等待一段时间再次检测
			time.Sleep(10 * time.Second)
			if pingCheck(targetIP) {
				logInfo("重连成功，网络已恢复")
			} else {
				logError("重连后网络仍然异常")
			}
		} else {
			logError("网络重连失败")
		}
	}

	logInfo("=== 网络检测完成 ===")
}

// 首次启动进行多次登录尝试：最多max次，每次间隔delay，直到成功则停止
func initialLoginAttempts(max int, delay time.Duration) {
    logInfo(fmt.Sprintf("首次启动进行最多%d次登录尝试，间隔%ds", max, int(delay.Seconds())))
    for i := 1; i <= max; i++ {
        ok := reconnectNetwork()
        if ok {
            logInfo(fmt.Sprintf("第%d次登录成功，停止重试", i))
            return
        }
        if i < max {
            logInfo(fmt.Sprintf("第%d次登录失败，%ds后重试", i, int(delay.Seconds())))
            time.Sleep(delay)
        }
    }
    logError("登录尝试次数已达上限，继续进入常规检测循环")
}

func main() {
    // 设置随机数种子
    rand.Seed(time.Now().UnixNano())

    // 优先确定日志写入位置为可执行文件所在目录
    execDir, err := getExecutableDir()
    if err != nil {
        // 回退到当前工作目录
        execDir, _ = os.Getwd()
    }
    logPath := filepath.Join(execDir, "campus-network.log")

    // 创建/打开日志文件（提前初始化，便于后续 loadConfig 写入日志）
    logFile, err = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
    if err != nil {
        // 如果无法创建日志文件，使用标准输出（GUI 模式下不可见，但不阻塞）
        logFile = nil
    } else {
        log.SetOutput(logFile)
    }
    defer func() {
        if logFile != nil {
            logFile.Close()
        }
    }()

    // 设置日志格式
    log.SetFlags(log.LstdFlags | log.Lshortfile)
    logInfo("日志初始化完成")

    // 加载配置文件（仅写日志，不使用控制台输出）
    if err := loadConfig(); err != nil {
        logError(fmt.Sprintf("配置加载失败: %v", err))
        logError("请确保程序目录下存在 campus_network_config.json 配置文件")
        os.Exit(1)
    }

    logInfo("校园网自动连接服务启动")
    logInfo(fmt.Sprintf("检测目标: %s", targetIP))
    logInfo(fmt.Sprintf("检测间隔: %d秒", config.CheckInterval))
    logInfo(fmt.Sprintf("使用账号: %s", config.UserAccount))
    logInfo(fmt.Sprintf("运营商: %s", config.Operator))

    // 首次启动进行最多20次、间隔5秒的登录尝试，直到成功
    initialLoginAttempts(20, 5*time.Second)

    // 首次登录尝试后，执行一次网络检测以确认状态
    performCheck()

	// 根据配置文件设置检测间隔
	checkInterval := time.Duration(config.CheckInterval) * time.Second
	
	// 创建定时器
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	logInfo("定时服务已启动，等待下次检测...")

	// 主循环
	for {
		select {
		case <-ticker.C:
			performCheck()
		}
	}
}
