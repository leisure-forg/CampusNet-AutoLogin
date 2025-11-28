import sys
import os
import json
import winreg
from pathlib import Path

# 屏蔽 Qt 字体分类日志，避免出现 EUDC.TTE 警告
# 需在导入/初始化 Qt 组件前设置该环境变量
os.environ.setdefault("QT_LOGGING_RULES", "qt.qpa.fonts=false")

from PyQt5.QtCore import Qt
from PyQt5.QtGui import QIcon, QPixmap
from PyQt5.QtWidgets import (
    QApplication,
    QMainWindow,
    QWidget,
    QHBoxLayout,
    QVBoxLayout,
    QLabel,
    QLineEdit,
    QPushButton,
    QFormLayout,
    QFrame,
    QSizePolicy,
    QStackedWidget,
    QSpinBox,
    QCheckBox,
    QMessageBox,
    QRadioButton,
    QButtonGroup,
)


class ScaledImageLabel(QLabel):
    def __init__(self, image_path: Path, parent=None):
        super().__init__(parent)
        self._pix = QPixmap(str(image_path))
        self.setAlignment(Qt.AlignCenter)
        self.setSizePolicy(QSizePolicy.Expanding, QSizePolicy.Expanding)

    def resizeEvent(self, event):
        super().resizeEvent(event)
        if not self._pix.isNull():
            scaled = self._pix.scaled(self.size(), Qt.KeepAspectRatio, Qt.SmoothTransformation)
            self.setPixmap(scaled)


class LoginWindow(QMainWindow):
    def __init__(self):
        super().__init__()
        self.setWindowTitle("校园网登录")

        # 资源目录：开发环境使用脚本目录；打包后使用 _MEIPASS 解压目录
        if hasattr(sys, "_MEIPASS"):
            resource_dir = Path(sys._MEIPASS)
        else:
            resource_dir = Path(__file__).resolve().parent

        # 运行目录：打包后为可执行文件所在目录；开发时为脚本目录
        if getattr(sys, "frozen", False):
            runtime_dir = Path(sys.executable).resolve().parent
        else:
            runtime_dir = Path(__file__).resolve().parent

        # 项目目录：优先使用当前工作目录（便于将 JSON 放在当前项目目录）
        project_dir = Path.cwd()

        self.resource_dir = resource_dir
        self.runtime_dir = runtime_dir
        self.project_dir = project_dir

        self.bg_path = self.resource_dir / "background.jpg"
        self.icon_path = self.resource_dir / "icon.png"
        # 配置文件路径：加载时会优先从当前工作目录读取；保存始终写入当前工作目录
        self.config_path = self.project_dir / "campus_network_config.json"

        if self.icon_path.exists():
            self.setWindowIcon(QIcon(str(self.icon_path)))

        # 使用堆叠页实现登录页 -> 配置页
        self.stacked = QStackedWidget()
        self.setCentralWidget(self.stacked)

        self.login_page = self.create_login_page()
        self.config_page = self.create_config_page()
        self.stacked.addWidget(self.login_page)
        self.stacked.addWidget(self.config_page)

        self.setStyleSheet(
            """
            QWidget { background: #ffffff; }
            QPushButton { background-color: #1677ff; color: #ffffff; border: none; border-radius: 6px; padding: 8px 16px; }
            QPushButton:hover { background-color: #3e8df7; }
            QPushButton:pressed { background-color: #0f5fd4; }
            QLineEdit { padding: 8px; border: 1px solid #d9d9d9; border-radius: 6px; }
            QSpinBox { padding: 6px; border: 1px solid #d9d9d9; border-radius: 6px; }
            QFrame#RightPanel { background: #ffffff; }
            QFrame#LeftPanel { background: #ffffff; }
            """
        )

        self.resize(1340, 600)
        self.load_config()

    def create_login_page(self) -> QWidget:
        central = QWidget()
        root_layout = QHBoxLayout(central)
        root_layout.setContentsMargins(0, 0, 0, 0)
        root_layout.setSpacing(0)

        left = QFrame()
        left.setObjectName("LeftPanel")
        left_layout = QVBoxLayout(left)
        left_layout.setContentsMargins(0, 0, 0, 0)
        left_layout.setSpacing(0)
        left_img = ScaledImageLabel(self.bg_path)
        left_layout.addWidget(left_img)

        right = QFrame()
        right.setObjectName("RightPanel")
        right_layout = QVBoxLayout(right)
        right_layout.setContentsMargins(40, 40, 40, 40)
        right_layout.setSpacing(20)

        badge = QLabel()
        badge.setAlignment(Qt.AlignCenter)
        if self.icon_path.exists():
            badge_pix = QPixmap(str(self.icon_path)).scaled(120, 120, Qt.KeepAspectRatio, Qt.SmoothTransformation)
            badge.setPixmap(badge_pix)
        right_layout.addWidget(badge)

        title = QLabel("登录校园网")
        title.setAlignment(Qt.AlignCenter)
        title.setStyleSheet("font-size:22px; font-weight:600; color:#333;")
        right_layout.addWidget(title)

        form = QFormLayout()
        form.setSpacing(12)
        self.username = QLineEdit()
        self.username.setPlaceholderText("请输入校园网账号")
        self.password = QLineEdit()
        self.password.setEchoMode(QLineEdit.Password)
        self.password.setPlaceholderText("请输入校园网密码")
        form.addRow("账号", self.username)
        form.addRow("密码", self.password)
        right_layout.addLayout(form)

        login_btn = QPushButton("登录")
        login_btn.setFixedHeight(40)
        login_btn.clicked.connect(self.go_to_config)
        right_layout.addWidget(login_btn)

        right_layout.addStretch(1)

        root_layout.addWidget(left, stretch=2)
        root_layout.addWidget(right, stretch=1)
        return central

    def create_config_page(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        layout.setContentsMargins(40, 40, 40, 40)
        layout.setSpacing(16)

        header = QLabel("自动连接配置")
        header.setAlignment(Qt.AlignLeft)
        header.setStyleSheet("font-size:20px; font-weight:600; color:#333;")
        layout.addWidget(header)

        # 校徽放置在标题下方更合适
        badge = QLabel()
        if self.icon_path.exists():
            badge_pix = QPixmap(str(self.icon_path)).scaled(80, 80, Qt.KeepAspectRatio, Qt.SmoothTransformation)
            badge.setPixmap(badge_pix)
        layout.addWidget(badge)

        form = QFormLayout()
        form.setSpacing(12)

        self.interval_spin = QSpinBox()
        self.interval_spin.setRange(10, 86400)
        self.interval_spin.setSingleStep(60)
        self.interval_spin.setSuffix(" 秒")

        self.autostart_check = QCheckBox("开机自启动")

        # 运营商选择（单选）
        self.radio_campus = QRadioButton("校园网")
        self.radio_cmcc = QRadioButton("移动")
        self.radio_unicom = QRadioButton("联通")
        self.radio_telecom = QRadioButton("电信")
        self.operator_group = QButtonGroup(page)
        self.operator_group.addButton(self.radio_campus)
        self.operator_group.addButton(self.radio_cmcc)
        self.operator_group.addButton(self.radio_unicom)
        self.operator_group.addButton(self.radio_telecom)
        # 默认校园网
        self.radio_campus.setChecked(True)
        # 行内排列
        op_row = QHBoxLayout()
        op_row.addWidget(self.radio_campus)
        op_row.addWidget(self.radio_cmcc)
        op_row.addWidget(self.radio_unicom)
        op_row.addWidget(self.radio_telecom)

        form.addRow("检测登录间隔", self.interval_spin)
        form.addRow("是否开机自启动", self.autostart_check)
        form.addRow("运营商", op_row)
        layout.addLayout(form)

        save_btn = QPushButton("保存")
        save_btn.setFixedHeight(40)
        save_btn.clicked.connect(self.save_config)
        layout.addWidget(save_btn)

        layout.addStretch(1)
        return page

    def go_to_config(self):
        # 简单校验：账号与密码不能为空
        if not self.username.text().strip() or not self.password.text().strip():
            QMessageBox.warning(self, "提示", "请填写账号和密码")
            return
        self.stacked.setCurrentWidget(self.config_page)

    def load_config(self):
        # 读取优先顺序：当前工作目录 -> 运行目录
        cfg_paths = [
            self.project_dir / "campus_network_config.json",
            self.runtime_dir / "campus_network_config.json",
        ]
        data = {}
        for p in cfg_paths:
            if p.exists():
                try:
                    data = json.loads(p.read_text(encoding="utf-8"))
                except Exception:
                    data = {}
                break

        self.username.setText(str(data.get("user_account", "")))
        self.password.setText(str(data.get("user_password", "")))
        self.interval_spin.setValue(int(data.get("check_interval", 3600)))
        self.autostart_check.setChecked(bool(data.get("auto_start", True)))
        # 设置运营商单选
        operator = str(data.get("operator", "campus"))
        if operator == "cmcc":
            self.radio_cmcc.setChecked(True)
        elif operator == "unicom":
            self.radio_unicom.setChecked(True)
        elif operator == "telecom":
            self.radio_telecom.setChecked(True)
        else:
            self.radio_campus.setChecked(True)

    def save_config(self):
        cfg = {
            "user_account": self.username.text().strip(),
            "user_password": self.password.text().strip(),
            "check_interval": int(self.interval_spin.value()),
            "auto_start": bool(self.autostart_check.isChecked()),
            "operator": self._get_operator_code(),
        }
        try:
            self.config_path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
        except Exception as e:
            QMessageBox.critical(self, "保存失败", f"写入配置文件失败:\n{e}")
            return
        # 将程序与注册表关联/取消关联用于开机自启
        try:
            self._apply_startup_registry(cfg["auto_start"]) 
        except Exception as e:
            QMessageBox.warning(self, "注册表设置异常", f"开机自启设置失败:\n{e}")
        else:
            QMessageBox.information(self, "保存成功", "配置已保存并更新开机自启设置")

    def _get_operator_code(self) -> str:
        if self.radio_cmcc.isChecked():
            return "cmcc"
        if self.radio_unicom.isChecked():
            return "unicom"
        if self.radio_telecom.isChecked():
            return "telecom"
        return "campus"

    def _apply_startup_registry(self, enable: bool):
        reg_subkey = r"Software\Microsoft\Windows\CurrentVersion\Run"
        value_name = "CampusNetworkSilent"
        # 采用运行目录定位 campus-network-silent.exe，确保与打包后的 login.exe 同目录生效
        exe_path = str((self.runtime_dir / "campus-network-silent.exe").resolve())

        # 写入或删除 REG_SZ 值
        with winreg.CreateKey(winreg.HKEY_CURRENT_USER, reg_subkey) as key:
            if enable:
                winreg.SetValueEx(key, value_name, 0, winreg.REG_SZ, f'"{exe_path}"')
            else:
                try:
                    winreg.DeleteValue(key, value_name)
                except FileNotFoundError:
                    pass


def main():
    app = QApplication(sys.argv)
    app.setAttribute(Qt.AA_UseHighDpiPixmaps)
    win = LoginWindow()
    win.show()
    sys.exit(app.exec_())


if __name__ == "__main__":
    main()