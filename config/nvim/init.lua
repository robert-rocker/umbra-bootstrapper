-- Umbra Neovim configuration (ADR 0050: plain shared config for Linux, WSL, macOS, Windows).
vim.g.mapleader = " "
vim.opt.number = true
vim.opt.relativenumber = true
vim.opt.termguicolors = true
vim.opt.clipboard = "unnamedplus"
vim.opt.updatetime = 250

local lazypath = vim.fn.stdpath("data") .. "/lazy/lazy.nvim"
if not vim.uv.fs_stat(lazypath) then
  vim.fn.system({
    "git",
    "clone",
    "--filter=blob:none",
    "https://github.com/folke/lazy.nvim.git",
    "--branch=stable",
    lazypath,
  })
end
vim.opt.rtp:prepend(lazypath)

vim.g.umbra_variant = "{{THEME_KEY}}"
pcall(vim.cmd, "colorscheme umbra")

if vim.fn.isdirectory(vim.fn.stdpath("config") .. "/lua/plugins") == 1 then
  require("lazy").setup("plugins", {
    defaults = { lazy = false },
    install = { missing = true },
  })
end
