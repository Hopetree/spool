import { Space, Tag } from "antd";
import { Link } from "react-router-dom";

interface RecentAccessItem {
  id: string;
  name: string;
}

interface Props {
  items: RecentAccessItem[];
  to: (item: RecentAccessItem) => string;
}

/** Browser-local recently visited assets, shown directly above a list. */
export default function RecentAccess({ items, to }: Props) {
  return (
    <div className="recent-access">
      <span className="recent-access-label">最近访问：</span>
      {items.length === 0 ? (
        <span className="recent-access-empty">暂无记录</span>
      ) : (
        <Space size={[8, 8]} wrap>
          {items.map((item) => (
            <Tag key={item.id} className="recent-access-tag">
              <Link to={to(item)}>{item.name}</Link>
            </Tag>
          ))}
        </Space>
      )}
    </div>
  );
}
