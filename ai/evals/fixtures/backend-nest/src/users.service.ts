import { Injectable } from "@nestjs/common";

export interface User { id: number; name: string; email: string }

@Injectable()
export class UsersService {
  private readonly items: User[] = [];
  findAll(): User[] { return this.items; }
  create(name: string, email: string): User {
    const user = { id: this.items.length + 1, name, email };
    this.items.push(user);
    return user;
  }
}
