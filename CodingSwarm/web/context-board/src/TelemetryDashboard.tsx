import React from 'react'
import { Line } from 'react-chartjs-2'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler,
} from 'chart.js'
import { Activity, Thermometer, Server, Clock } from 'lucide-react'

ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
)

interface TelemetryData {
  ramHistory: number[]
  tempHistory: number[]
  taskQueueDepth: number
  activeAgent: string
  totalTasks: number
  completedTasks: number
  failedTasks: number
  retryCount: number
}

interface TelemetryDashboardProps {
  telemetry: TelemetryData
}

export default function TelemetryDashboard({ telemetry }: TelemetryDashboardProps) {
  const ramData = {
    labels: telemetry.ramHistory.map((_, i) => i.toString()),
    datasets: [
      {
        label: 'RAM Usage (MB)',
        data: telemetry.ramHistory,
        borderColor: 'rgb(99, 102, 241)',
        backgroundColor: 'rgba(99, 102, 241, 0.1)',
        fill: true,
        tension: 0.4,
        pointRadius: 0,
        pointHoverRadius: 4,
      },
    ],
  }

  const tempData = {
    labels: telemetry.tempHistory.map((_, i) => i.toString()),
    datasets: [
      {
        label: 'Temperature (°C)',
        data: telemetry.tempHistory,
        borderColor: 'rgb(239, 68, 68)',
        backgroundColor: 'rgba(239, 68, 68, 0.1)',
        fill: true,
        tension: 0.4,
        pointRadius: 0,
        pointHoverRadius: 4,
      },
    ],
  }

  const ramOptions = {
    responsive: true,
    maintainAspectRatio: false,
    plugins: {
      legend: {
        display: false,
      },
      title: {
        display: true,
        text: 'Memory Usage Over Time',
        color: '#e4e4e7',
        font: { size: 14, weight: 'bold' as const },
      },
      tooltip: {
        mode: 'index' as const,
        intersect: false,
        backgroundColor: 'rgba(18, 18, 26, 0.95)',
        titleColor: '#e4e4e7',
        bodyColor: '#a1a1aa',
        borderColor: 'rgba(30, 30, 46, 0.5)',
        borderWidth: 1,
      },
    },
    scales: {
      x: {
        display: false,
      },
      y: {
        grid: {
          color: 'rgba(30, 30, 46, 0.3)',
        },
        ticks: {
          color: '#71717a',
          callback: (value: number) => `${(value / 1024).toFixed(1)}GB`,
        },
      },
    },
    animation: {
      duration: 0,
    },
  }

  const tempOptions = {
    responsive: true,
    maintainAspectRatio: false,
    plugins: {
      legend: {
        display: false,
      },
      title: {
        display: true,
        text: 'Thermal Profile',
        color: '#e4e4e7',
        font: { size: 14, weight: 'bold' as const },
      },
      tooltip: {
        mode: 'index' as const,
        intersect: false,
        backgroundColor: 'rgba(18, 18, 26, 0.95)',
        titleColor: '#e4e4e7',
        bodyColor: '#a1a1aa',
        borderColor: 'rgba(30, 30, 46, 0.5)',
        borderWidth: 1,
      },
    },
    scales: {
      x: {
        display: false,
      },
      y: {
        grid: {
          color: 'rgba(30, 30, 46, 0.3)',
        },
        ticks: {
          color: '#71717a',
          callback: (value: number) => `${value}°C`,
        },
      },
    },
    animation: {
      duration: 0,
    },
  }

  const stats = [
    {
      icon: Server,
      label: 'Active Agent',
      value: telemetry.activeAgent,
      color: 'text-swarm-primary',
    },
    {
      icon: Clock,
      label: 'Queue Depth',
      value: telemetry.taskQueueDepth.toString(),
      color: 'text-swarm-secondary',
    },
    {
      icon: Activity,
      label: 'Success Rate',
      value: telemetry.totalTasks > 0
        ? `${Math.round((telemetry.completedTasks / telemetry.totalTasks) * 100)}%`
        : '--',
      color: 'text-swarm-success',
    },
    {
      icon: Thermometer,
      label: 'Retries',
      value: telemetry.retryCount.toString(),
      color: 'text-swarm-warning',
    },
  ]

  return (
    <div className="h-full flex flex-col overflow-hidden">
      {/* Stats Grid */}
      <div className="grid grid-cols-4 gap-4 p-4 border-b border-swarm-border">
        {stats.map((stat, index) => (
          <div
            key={index}
            className="glass-panel rounded-lg p-4 border border-swarm-border"
          >
            <div className="flex items-center gap-3 mb-2">
              <stat.icon className={`w-5 h-5 ${stat.color}`} />
              <span className="text-sm text-swarm-muted">{stat.label}</span>
            </div>
            <div className={`text-2xl font-bold font-mono ${stat.color}`}>
              {stat.value}
            </div>
          </div>
        ))}
      </div>

      {/* Charts */}
      <div className="flex-1 grid grid-cols-2 gap-4 p-4 overflow-hidden">
        {/* RAM Chart */}
        <div className="glass-panel rounded-lg border border-swarm-border flex flex-col">
          <div className="p-3 border-b border-swarm-border flex items-center justify-between">
            <h3 className="font-semibold text-swarm-text">Memory Usage</h3>
            <div className="flex items-center gap-2 text-xs">
              <span className="flex items-center gap-1">
                <span className="w-2 h-2 rounded-full bg-swarm-primary" />
                Peak: {telemetry.ramHistory.length > 0
                  ? `${(Math.max(...telemetry.ramHistory) / 1024).toFixed(2)}GB`
                  : '--'}
              </span>
              <span className="text-swarm-muted">|</span>
              <span className="text-swarm-muted">
                Current: {telemetry.ramHistory.length > 0
                  ? `${(telemetry.ramHistory[telemetry.ramHistory.length - 1] / 1024).toFixed(2)}GB`
                  : '--'}
              </span>
            </div>
          </div>
          <div className="flex-1 p-3">
            <Line data={ramData} options={ramOptions} height={200} />
          </div>
        </div>

        {/* Temperature Chart */}
        <div className="glass-panel rounded-lg border border-swarm-border flex flex-col">
          <div className="p-3 border-b border-swarm-border flex items-center justify-between">
            <h3 className="font-semibold text-swarm-text">Thermal Profile</h3>
            <div className="flex items-center gap-2 text-xs">
              <span className="flex items-center gap-1">
                <span className="w-2 h-2 rounded-full bg-swarm-error" />
                Peak: {telemetry.tempHistory.length > 0
                  ? `${Math.max(...telemetry.tempHistory)}°C`
                  : '--'}
              </span>
              <span className="text-swarm-muted">|</span>
              <span className="text-swarm-muted">
                Current: {telemetry.tempHistory.length > 0
                  ? `${telemetry.tempHistory[telemetry.tempHistory.length - 1]}°C`
                  : '--'}
              </span>
            </div>
          </div>
          <div className="flex-1 p-3">
            <Line data={tempData} options={tempOptions} height={200} />
          </div>
        </div>
      </div>

      {/* Task Summary */}
      <div className="px-4 pb-4">
        <div className="glass-panel rounded-lg border border-swarm-border p-4">
          <h3 className="font-semibold text-swarm-text mb-3">Task Summary</h3>
          <div className="grid grid-cols-3 gap-4">
            <div className="flex items-center justify-between p-3 bg-swarm-panel rounded-lg">
              <span className="text-sm text-swarm-muted">Total Tasks</span>
              <span className="font-mono text-lg text-swarm-text">{telemetry.totalTasks}</span>
            </div>
            <div className="flex items-center justify-between p-3 bg-swarm-panel rounded-lg">
              <span className="text-sm text-swarm-muted">Completed</span>
              <span className="font-mono text-lg text-swarm-success">{telemetry.completedTasks}</span>
            </div>
            <div className="flex items-center justify-between p-3 bg-swarm-panel rounded-lg">
              <span className="text-sm text-swarm-muted">Failed</span>
              <span className="font-mono text-lg text-swarm-error">{telemetry.failedTasks}</span>
            </div>
          </div>

          {/* Progress Bar */}
          <div className="mt-4">
            <div className="flex items-center justify-between text-xs text-swarm-muted mb-2">
              <span>Completion Progress</span>
              <span>
                {telemetry.totalTasks > 0
                  ? `${Math.round((telemetry.completedTasks / telemetry.totalTasks) * 100)}%`
                  : '0%'}
              </span>
            </div>
            <div className="h-2 bg-swarm-panel rounded-full overflow-hidden">
              <div
                className="h-full bg-gradient-to-r from-swarm-primary to-swarm-secondary transition-all duration-300"
                style={{
                  width: `${telemetry.totalTasks > 0
                    ? (telemetry.completedTasks / telemetry.totalTasks) * 100
                    : 0}%`,
                }}
              />
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
