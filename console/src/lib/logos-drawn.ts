// The drawings of logos-tools.ts, from simple-icons (CC0), by slug. Each is
// imported as a file: the package's own module holds all its icons, and what
// one part of the console takes from it comes with the first page.
import alpinelinux from "simple-icons/icons/alpinelinux.svg?raw";
import angular from "simple-icons/icons/angular.svg?raw";
import ansible from "simple-icons/icons/ansible.svg?raw";
import apachekafka from "simple-icons/icons/apachekafka.svg?raw";
import apachemaven from "simple-icons/icons/apachemaven.svg?raw";
import astro from "simple-icons/icons/astro.svg?raw";
import bun from "simple-icons/icons/bun.svg?raw";
import celery from "simple-icons/icons/celery.svg?raw";
import css from "simple-icons/icons/css.svg?raw";
import dart from "simple-icons/icons/dart.svg?raw";
import debian from "simple-icons/icons/debian.svg?raw";
import deno from "simple-icons/icons/deno.svg?raw";
import django from "simple-icons/icons/django.svg?raw";
import dotenv from "simple-icons/icons/dotenv.svg?raw";
import dotnet from "simple-icons/icons/dotnet.svg?raw";
import drizzle from "simple-icons/icons/drizzle.svg?raw";
import elixir from "simple-icons/icons/elixir.svg?raw";
import eslint from "simple-icons/icons/eslint.svg?raw";
import express from "simple-icons/icons/express.svg?raw";
import fastapi from "simple-icons/icons/fastapi.svg?raw";
import fedora from "simple-icons/icons/fedora.svg?raw";
import flask from "simple-icons/icons/flask.svg?raw";
import flutter from "simple-icons/icons/flutter.svg?raw";
import githubactions from "simple-icons/icons/githubactions.svg?raw";
import gnubash from "simple-icons/icons/gnubash.svg?raw";
import go from "simple-icons/icons/go.svg?raw";
import gradle from "simple-icons/icons/gradle.svg?raw";
import graphql from "simple-icons/icons/graphql.svg?raw";
import gunicorn from "simple-icons/icons/gunicorn.svg?raw";
import helm from "simple-icons/icons/helm.svg?raw";
import html5 from "simple-icons/icons/html5.svg?raw";
import javascript from "simple-icons/icons/javascript.svg?raw";
import json from "simple-icons/icons/json.svg?raw";
import kotlin from "simple-icons/icons/kotlin.svg?raw";
import kubernetes from "simple-icons/icons/kubernetes.svg?raw";
import laravel from "simple-icons/icons/laravel.svg?raw";
import lua from "simple-icons/icons/lua.svg?raw";
import make from "simple-icons/icons/make.svg?raw";
import markdown from "simple-icons/icons/markdown.svg?raw";
import natsdotio from "simple-icons/icons/natsdotio.svg?raw";
import nestjs from "simple-icons/icons/nestjs.svg?raw";
import nextdotjs from "simple-icons/icons/nextdotjs.svg?raw";
import npm from "simple-icons/icons/npm.svg?raw";
import nuget from "simple-icons/icons/nuget.svg?raw";
import nuxt from "simple-icons/icons/nuxt.svg?raw";
import openjdk from "simple-icons/icons/openjdk.svg?raw";
import pnpm from "simple-icons/icons/pnpm.svg?raw";
import poetry from "simple-icons/icons/poetry.svg?raw";
import prettier from "simple-icons/icons/prettier.svg?raw";
import prisma from "simple-icons/icons/prisma.svg?raw";
import pypi from "simple-icons/icons/pypi.svg?raw";
import react from "simple-icons/icons/react.svg?raw";
import redhat from "simple-icons/icons/redhat.svg?raw";
import remix from "simple-icons/icons/remix.svg?raw";
import ruby from "simple-icons/icons/ruby.svg?raw";
import rubygems from "simple-icons/icons/rubygems.svg?raw";
import rubyonrails from "simple-icons/icons/rubyonrails.svg?raw";
import rust from "simple-icons/icons/rust.svg?raw";
import sass from "simple-icons/icons/sass.svg?raw";
import solid from "simple-icons/icons/solid.svg?raw";
import spring from "simple-icons/icons/spring.svg?raw";
import sqlite from "simple-icons/icons/sqlite.svg?raw";
import svelte from "simple-icons/icons/svelte.svg?raw";
import swift from "simple-icons/icons/swift.svg?raw";
import tailwindcss from "simple-icons/icons/tailwindcss.svg?raw";
import terraform from "simple-icons/icons/terraform.svg?raw";
import toml from "simple-icons/icons/toml.svg?raw";
import typescript from "simple-icons/icons/typescript.svg?raw";
import ubuntu from "simple-icons/icons/ubuntu.svg?raw";
import vite from "simple-icons/icons/vite.svg?raw";
import vuedotjs from "simple-icons/icons/vuedotjs.svg?raw";
import webrtc from "simple-icons/icons/webrtc.svg?raw";
import yaml from "simple-icons/icons/yaml.svg?raw";
import yarn from "simple-icons/icons/yarn.svg?raw";
import zig from "simple-icons/icons/zig.svg?raw";

export const drawn = Object.entries({
  alpinelinux,
  angular,
  ansible,
  apachekafka,
  apachemaven,
  astro,
  bun,
  celery,
  css,
  dart,
  debian,
  deno,
  django,
  dotenv,
  dotnet,
  drizzle,
  elixir,
  eslint,
  express,
  fastapi,
  fedora,
  flask,
  flutter,
  githubactions,
  gnubash,
  go,
  gradle,
  graphql,
  gunicorn,
  helm,
  html5,
  javascript,
  json,
  kotlin,
  kubernetes,
  laravel,
  lua,
  make,
  markdown,
  natsdotio,
  nestjs,
  nextdotjs,
  npm,
  nuget,
  nuxt,
  openjdk,
  pnpm,
  poetry,
  prettier,
  prisma,
  pypi,
  react,
  redhat,
  remix,
  ruby,
  rubygems,
  rubyonrails,
  rust,
  sass,
  solid,
  spring,
  sqlite,
  svelte,
  swift,
  tailwindcss,
  terraform,
  toml,
  typescript,
  ubuntu,
  vite,
  vuedotjs,
  webrtc,
  yaml,
  yarn,
  zig,
}).map(([slug, svg]) => [slug, / d="([^"]+)"/.exec(svg)![1]!] as const);
