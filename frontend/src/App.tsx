import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Route, Routes } from 'react-router-dom'

import { Footer } from './components/layout/Footer'
import { Navbar } from './components/layout/Navbar'
import { AuditLog } from './pages/AuditLog'
import { Benchmarks } from './pages/Benchmarks'
import { FleetMonitor } from './pages/FleetMonitor'
import { Home } from './pages/Home'
import { Policies } from './pages/Policies'

const queryClient = new QueryClient()

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <div className="flex min-h-dvh flex-col">
          <Navbar />
          <main className="flex-1">
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/policies" element={<Policies />} />
              <Route path="/fleet" element={<FleetMonitor />} />
              <Route path="/audit" element={<AuditLog />} />
              <Route path="/benchmarks" element={<Benchmarks />} />
            </Routes>
          </main>
          <Footer />
        </div>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
