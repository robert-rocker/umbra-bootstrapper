import { useEffect, useState } from "react";

export function UserList() {
  const [users, setUsers] = useState<any[]>([]);
  useEffect(() => {
    fetch("/api/users").then((r) => r.json()).then((data: any) => setUsers(data));
  }, []);
  return (
    <ul>
      {users.map((u, i) => (
        <li key={i}>{u.name}</li>
      ))}
    </ul>
  );
}
