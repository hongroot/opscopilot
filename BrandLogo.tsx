import {
  siJira,
  siGitlab,
  siGithub,
  siArgo,
  siDify,
  siElastic,
  siElasticsearch,
  siOpentelemetry,
  siPrometheus,
  siGrafana,
  siJaeger,
  siKubernetes,
  siRancher,
  siHelm,
  siDocker,
  siMysql,
  siPostgresql,
  siMongodb,
  siClickhouse,
  siTidb,
  siRedis,
  siApachekafka,
  siApacherocketmq,
  siRabbitmq,
  siGooglecloud,
  siAlibabacloud,
  siHuawei,
  type SimpleIcon,
} from "simple-icons";

/**
 * 连接器品牌标识：
 * - si: Simple Icons 官方路径 + 品牌色
 * - img: public/brand 下的官方风格彩色/单色 SVG
 * - mono: 品牌字母/汉字标（官方图标库未收录的产品）
 */
type Brand =
  | { kind: "si"; icon: SimpleIcon }
  | { kind: "img"; src: string }
  | { kind: "mono"; text: string; color: string };

const si = (icon: SimpleIcon): Brand => ({ kind: "si", icon });
const mono = (text: string, color: string): Brand => ({
  kind: "mono",
  text,
  color,
});

const brands: Record<string, Brand> = {
  // 消息通知（官方图标库未收录，使用品牌色汉字标）
  钉钉: mono("钉", "#1677FF"),
  飞书: mono("飞", "#3370FF"),
  企业微信: mono("企", "#07C160"),
  // 研发协作（Jenkins / 禅道在 Directory 中保留专用官方素材）
  Jira: si(siJira),
  GitLab: si(siGitlab),
  GitHub: si(siGithub),
  "Argo CD": si(siArgo),
  Dify: si(siDify),
  // 可观测性
  ELK: si(siElastic),
  OpenTelemetry: si(siOpentelemetry),
  Prometheus: si(siPrometheus),
  Grafana: si(siGrafana),
  Loki: mono("L", "#F46800"),
  Jaeger: si(siJaeger),
  Tempo: mono("T", "#6C8DFF"),
  Alertmanager: mono("A", "#E6522C"),
  // 云原生
  Kubernetes: si(siKubernetes),
  Rancher: si(siRancher),
  Karmada: mono("K", "#326CE5"),
  Helm: si(siHelm),
  Docker: si(siDocker),
  // 数据库
  MySQL: si(siMysql),
  PostgreSQL: si(siPostgresql),
  MongoDB: si(siMongodb),
  Elasticsearch: si(siElasticsearch),
  ClickHouse: si(siClickhouse),
  Oracle: mono("O", "#C74634"),
  "SQL Server": mono("SQL", "#A91D22"),
  TiDB: si(siTidb),
  // 中间件
  Redis: si(siRedis),
  Kafka: si(siApachekafka),
  RocketMQ: si(siApacherocketmq),
  RabbitMQ: si(siRabbitmq),
  Nacos: mono("N", "#0078E8"),
  ZooKeeper: mono("Z", "#4A8A5C"),
  // 云平台（托管 K8s 服务使用其云厂商品牌）
  "华为云 CCE": si(siHuawei),
  "AWS EKS": { kind: "img", src: "/brand/aws.svg" },
  "Google GKE": si(siGooglecloud),
  "阿里云 ACK": si(siAlibabacloud),
  "腾讯云 TKE": { kind: "img", src: "/brand/tencentcloud.svg" },
  "火山引擎 VKE": { kind: "img", src: "/brand/volcengine.svg" },
};

export function brandOf(name: string): Brand | null {
  return brands[name] || null;
}

function luminance(hex: string) {
  const c = hex.replace("#", "");
  const full = c.length === 3 ? c.split("").map((x) => x + x).join("") : c;
  const [r, g, b] = [0, 2, 4].map((i) =>
    parseInt(full.slice(i, i + 2), 16) / 255,
  );
  const lin = (v: number) =>
    v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

/** 浅色品牌（如 ClickHouse 黄）在白底层上对比度不足时压暗 */
function inkOf(hex: string) {
  return luminance(hex) > 0.6 ? "#22282A" : "#" + hex;
}

export function brandHex(name: string): string | null {
  const b = brandOf(name);
  if (!b) return null;
  if (b.kind === "si") return "#" + b.icon.hex;
  if (b.kind === "mono") return b.color;
  return null;
}

export function brandColor(name: string): string | null {
  const b = brandOf(name);
  if (!b) return null;
  if (b.kind === "si") return inkOf(b.icon.hex);
  if (b.kind === "mono") return b.color;
  return null;
}

export function BrandMark({ name, size = 21 }: { name: string; size?: number }) {
  const b = brandOf(name);
  if (!b) return null;
  if (b.kind === "si") {
    const color = inkOf(b.icon.hex);
    return (
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        aria-hidden
        focusable="false"
      >
        <path d={b.icon.path} fill={color} />
      </svg>
    );
  }
  if (b.kind === "img") {
    return (
      <img
        src={b.src}
        width={size + 3}
        height={size + 3}
        alt=""
        aria-hidden
        draggable={false}
        style={{ objectFit: "contain" }}
      />
    );
  }
  return (
    <span
      className="brand-mono"
      style={{
        color: b.color,
        fontSize: b.text.length > 1 ? 12.5 : 18,
      }}
      aria-hidden
    >
      {b.text}
    </span>
  );
}
